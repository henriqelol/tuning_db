// Package tuning computes MySQL configuration parameters from the machine size
// (memory and vCPUs).
package tuning

import (
	"errors"
	"fmt"
	"strings"
)

// Input describes the machine MySQL will run on.
type Input struct {
	MemoryGB  float64 `json:"memory_gb"`
	VCPUs     int     `json:"vcpus"`
	DBType    string  `json:"db_type,omitempty"`
	DBVersion string  `json:"db_version,omitempty"`
}

// SupportedVersions lists the accepted MySQL versions. 8.0 is the default when db_version is omitted.
var SupportedVersions = []string{"8.0", "8.4"}

const (
	minMemoryGB = 1
	maxMemoryGB = 1024
	maxVCPUs    = 256

	poolChunkMB = 128 // innodb_buffer_pool_size is rounded down to a multiple of this value
)

// Normalize fills in default values and validates the input.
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
		errs = append(errs, fmt.Errorf("unsupported db_type %q: use \"mysql\"", in.DBType))
	}
	if !supported(in.DBVersion) {
		errs = append(errs, fmt.Errorf("unsupported db_version %q: use %s", in.DBVersion, strings.Join(SupportedVersions, " or ")))
	}
	if in.MemoryGB < minMemoryGB || in.MemoryGB > maxMemoryGB {
		errs = append(errs, fmt.Errorf("memory_gb must be between %d and %d", minMemoryGB, maxMemoryGB))
	}
	if in.VCPUs < 1 || in.VCPUs > maxVCPUs {
		errs = append(errs, fmt.Errorf("vcpus must be between 1 and %d", maxVCPUs))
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

// Params holds the recommended parameters, in the order they appear in the .cnf file.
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

// Calculate returns the parameters for the given machine. The input must have
// been normalized with Normalize.
func Calculate(in Input) Params {
	memoryMB := int(in.MemoryGB * 1024)

	// Small machines need headroom for the OS and per-connection memory.
	ratio := 0.7
	if in.MemoryGB <= 2 {
		ratio = 0.5
	}
	poolMB := int(float64(memoryMB)*ratio) / poolChunkMB * poolChunkMB
	if poolMB < poolChunkMB {
		poolMB = poolChunkMB
	}

	// One instance per vCPU, with at least 1 GB of buffer pool per instance.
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
		// Same formula as MySQL's autosizing (8 + max_connections/100, capped at 100).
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
	// In 8.4 the change buffer is disabled by default and the variable is deprecated.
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

// CNF renders a configuration file ready for /etc/mysql/conf.d/.
func (p Params) CNF(in Input) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Generated by tunning_db for MySQL %s, %g GB RAM, %d vCPU(s)\n", in.DBVersion, in.MemoryGB, in.VCPUs)
	fmt.Fprintf(&b, "# Reference: https://dev.mysql.com/doc/refman/%s/en/server-system-variables.html\n\n", in.DBVersion)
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
