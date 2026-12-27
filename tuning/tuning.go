// Package tuning calcula parâmetros de configuração do MySQL a partir do
// tamanho da máquina (memória e vCPUs).
package tuning

import (
	"errors"
	"fmt"
	"strings"
)

// Input descreve a máquina onde o MySQL vai rodar.
type Input struct {
	MemoryGB  float64 `json:"memory_gb"`
	VCPUs     int     `json:"vcpus"`
	DBType    string  `json:"db_type,omitempty"`
	DBVersion string  `json:"db_version,omitempty"`
}

// Versões suportadas. A 8.0 é o padrão quando db_version não é informado.
var SupportedVersions = []string{"8.0", "8.4"}

const (
	minMemoryGB = 1
	maxMemoryGB = 1024
	maxVCPUs    = 256

	poolChunkMB = 128 // innodb_buffer_pool_size é arredondado para múltiplos deste valor
)

// Normalize preenche os valores padrão e valida a entrada.
func (in *Input) Normalize() error {
	in.DBType = strings.ToLower(strings.TrimSpace(in.DBType))
	in.DBVersion = strings.TrimSpace(in.DBVersion)
	if in.DBType == "" {
		in.DBType = "mysql"
	}
	if in.DBVersion == "" {
		in.DBVersion = "8.0"
	}

	var errs []error
	if in.DBType != "mysql" {
		errs = append(errs, fmt.Errorf("db_type %q não suportado: use \"mysql\"", in.DBType))
	}
	if !supported(in.DBVersion) {
		errs = append(errs, fmt.Errorf("db_version %q não suportada: use %s", in.DBVersion, strings.Join(SupportedVersions, " ou ")))
	}
	if in.MemoryGB < minMemoryGB || in.MemoryGB > maxMemoryGB {
		errs = append(errs, fmt.Errorf("memory_gb deve estar entre %d e %d", minMemoryGB, maxMemoryGB))
	}
	if in.VCPUs < 1 || in.VCPUs > maxVCPUs {
		errs = append(errs, fmt.Errorf("vcpus deve estar entre 1 e %d", maxVCPUs))
	}
	return errors.Join(errs...)
}

func supported(v string) bool {
	for _, s := range SupportedVersions {
		if s == v {
			return true
		}
	}
	return false
}

// Params são os parâmetros recomendados, na ordem em que aparecem no .cnf.
type Params struct {
	MaxConnections            int    `json:"max_connections"`
	InnodbBufferPoolSize      string `json:"innodb_buffer_pool_size"`
	InnodbBufferPoolInstances int    `json:"innodb_buffer_pool_instances"`
	InnodbChangeBuffering     string `json:"innodb_change_buffering,omitempty"`
	InnodbFlushMethod         string `json:"innodb_flush_method"`
	InnodbFilePerTable        string `json:"innodb_file_per_table"`
	InnodbIOCapacity          int    `json:"innodb_io_capacity"`
	InnodbIOCapacityMax       int    `json:"innodb_io_capacity_max"`
	ThreadCacheSize           int    `json:"thread_cache_size"`
	TableOpenCache            int    `json:"table_open_cache"`
	ThreadStack               string `json:"thread_stack"`
	MaxAllowedPacket          string `json:"max_allowed_packet"`
	TmpTableSize              string `json:"tmp_table_size"`
	MaxHeapTableSize          string `json:"max_heap_table_size"`
	JoinBufferSize            string `json:"join_buffer_size"`
	SortBufferSize            string `json:"sort_buffer_size"`
	ReadBufferSize            string `json:"read_buffer_size"`
	SlowQueryLog              string `json:"slow_query_log"`
	SlowQueryLogFile          string `json:"slow_query_log_file"`
	LongQueryTime             int    `json:"long_query_time"`
	PerformanceSchema         string `json:"performance_schema"`
}

// Calculate devolve os parâmetros para a máquina descrita. A entrada deve ter
// passado por Normalize.
func Calculate(in Input) Params {
	memoryMB := int(in.MemoryGB * 1024)

	// Máquinas pequenas precisam de folga para o SO e as conexões.
	ratio := 0.7
	if in.MemoryGB <= 2 {
		ratio = 0.5
	}
	poolMB := int(float64(memoryMB)*ratio) / poolChunkMB * poolChunkMB
	if poolMB < poolChunkMB {
		poolMB = poolChunkMB
	}

	// Uma instância por vCPU, com no mínimo 1 GB de buffer pool por instância.
	instances := 1
	if poolMB >= 1024 {
		instances = min(in.VCPUs, poolMB/1024, 64)
	}

	maxConnections := max(50, int(in.MemoryGB*25))

	p := Params{
		MaxConnections:            maxConnections,
		InnodbBufferPoolSize:      formatMB(poolMB),
		InnodbBufferPoolInstances: instances,
		InnodbFlushMethod:         "O_DIRECT",
		InnodbFilePerTable:        "ON",
		InnodbIOCapacity:          200,
		InnodbIOCapacityMax:       400,
		// Mesma fórmula do autosizing do MySQL (8 + max_connections/100, até 100).
		ThreadCacheSize:   min(100, 8+maxConnections/100),
		TableOpenCache:    2000,
		ThreadStack:       "256K",
		MaxAllowedPacket:  "64M",
		TmpTableSize:      "16M",
		MaxHeapTableSize:  "16M",
		JoinBufferSize:    "2M",
		SortBufferSize:    "2M",
		ReadBufferSize:    "256K",
		SlowQueryLog:      "ON",
		SlowQueryLogFile:  "/var/log/mysql/slow_queries.log",
		LongQueryTime:     10,
		PerformanceSchema: "ON",
	}
	// Na 8.4 o change buffer já vem desativado e a variável está obsoleta.
	if in.DBVersion == "8.0" {
		p.InnodbChangeBuffering = "none"
	}
	return p
}

func formatMB(mb int) string {
	if mb%1024 == 0 {
		return fmt.Sprintf("%dG", mb/1024)
	}
	return fmt.Sprintf("%dM", mb)
}

// CNF gera o conteúdo de um arquivo de configuração pronto para
// /etc/mysql/conf.d/.
func (p Params) CNF(in Input) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Gerado pelo tunning_db para MySQL %s, %g GB de RAM e %d vCPU(s)\n", in.DBVersion, in.MemoryGB, in.VCPUs)
	fmt.Fprintf(&b, "# Referência: https://dev.mysql.com/doc/refman/%s/en/server-system-variables.html\n\n", in.DBVersion)
	b.WriteString("[mysqld]\n")
	line := func(k string, v any) { fmt.Fprintf(&b, "%s = %v\n", k, v) }

	line("max_connections", p.MaxConnections)
	line("innodb_buffer_pool_size", p.InnodbBufferPoolSize)
	line("innodb_buffer_pool_instances", p.InnodbBufferPoolInstances)
	if p.InnodbChangeBuffering != "" {
		line("innodb_change_buffering", p.InnodbChangeBuffering)
	}
	line("innodb_flush_method", p.InnodbFlushMethod)
	line("innodb_file_per_table", p.InnodbFilePerTable)
	line("innodb_io_capacity", p.InnodbIOCapacity)
	line("innodb_io_capacity_max", p.InnodbIOCapacityMax)
	line("thread_cache_size", p.ThreadCacheSize)
	line("table_open_cache", p.TableOpenCache)
	line("thread_stack", p.ThreadStack)
	line("max_allowed_packet", p.MaxAllowedPacket)
	line("tmp_table_size", p.TmpTableSize)
	line("max_heap_table_size", p.MaxHeapTableSize)
	line("join_buffer_size", p.JoinBufferSize)
	line("sort_buffer_size", p.SortBufferSize)
	line("read_buffer_size", p.ReadBufferSize)
	line("slow_query_log", p.SlowQueryLog)
	line("slow_query_log_file", p.SlowQueryLogFile)
	line("long_query_time", p.LongQueryTime)
	line("performance_schema", p.PerformanceSchema)
	return b.String()
}
