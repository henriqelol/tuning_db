package tuning

import (
	"strings"
	"testing"
)

func TestCalculate(t *testing.T) {
	cases := []struct {
		name          string
		in            Input
		pool          string
		instances     int
		maxConn       int
		changeBuffing string
	}{
		{"1 GB / 1 vCPU", Input{MemoryGB: 1, VCPUs: 1, DBVersion: "8.0"}, "512M", 1, 50, "none"},
		{"4 GB / 2 vCPU", Input{MemoryGB: 4, VCPUs: 2, DBVersion: "8.0"}, "2816M", 2, 100, "none"},
		{"16 GB / 4 vCPU", Input{MemoryGB: 16, VCPUs: 4, DBVersion: "8.0"}, "11392M", 4, 400, "none"},
		{"64 GB / 16 vCPU", Input{MemoryGB: 64, VCPUs: 16, DBVersion: "8.4"}, "45824M", 16, 1600, ""},
		{"poucas vCPUs limitam as instâncias", Input{MemoryGB: 32, VCPUs: 2, DBVersion: "8.0"}, "22912M", 2, 800, "none"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := Calculate(c.in)
			if p.InnodbBufferPoolSize != c.pool {
				t.Errorf("innodb_buffer_pool_size = %s, quero %s", p.InnodbBufferPoolSize, c.pool)
			}
			if p.InnodbBufferPoolInstances != c.instances {
				t.Errorf("innodb_buffer_pool_instances = %d, quero %d", p.InnodbBufferPoolInstances, c.instances)
			}
			if p.MaxConnections != c.maxConn {
				t.Errorf("max_connections = %d, quero %d", p.MaxConnections, c.maxConn)
			}
			if p.InnodbChangeBuffering != c.changeBuffing {
				t.Errorf("innodb_change_buffering = %q, quero %q", p.InnodbChangeBuffering, c.changeBuffing)
			}
		})
	}
}

func TestBufferPoolMultiploDe128M(t *testing.T) {
	for gb := 1.0; gb <= 256; gb *= 2 {
		p := Calculate(Input{MemoryGB: gb, VCPUs: 8, DBVersion: "8.0"})
		mb := parseMB(t, p.InnodbBufferPoolSize)
		if mb%poolChunkMB != 0 {
			t.Errorf("%g GB: buffer pool %s não é múltiplo de 128M", gb, p.InnodbBufferPoolSize)
		}
		if float64(mb) > gb*1024*0.7 {
			t.Errorf("%g GB: buffer pool %s passa de 70%% da RAM", gb, p.InnodbBufferPoolSize)
		}
	}
}

func parseMB(t *testing.T, s string) int {
	t.Helper()
	var n int
	var unit string
	for i, r := range s {
		if r < '0' || r > '9' {
			unit = s[i:]
			break
		}
		n = n*10 + int(r-'0')
	}
	switch unit {
	case "G":
		return n * 1024
	case "M":
		return n
	}
	t.Fatalf("unidade inesperada em %q", s)
	return 0
}

func TestNormalize(t *testing.T) {
	in := Input{MemoryGB: 4, VCPUs: 2}
	if err := in.Normalize(); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if in.DBType != "mysql" || in.DBVersion != "8.0" {
		t.Errorf("padrões não aplicados: %+v", in)
	}

	bad := Input{MemoryGB: 0.5, VCPUs: 0, DBType: "postgres", DBVersion: "5.7"}
	err := bad.Normalize()
	if err == nil {
		t.Fatal("esperava erro")
	}
	for _, field := range []string{"db_type", "db_version", "memory_gb", "vcpus"} {
		if !strings.Contains(err.Error(), field) {
			t.Errorf("erro não menciona %s: %v", field, err)
		}
	}
}

func TestCNF(t *testing.T) {
	in := Input{MemoryGB: 4, VCPUs: 2, DBVersion: "8.4"}
	cnf := Calculate(in).CNF(in)
	for _, want := range []string{"[mysqld]", "innodb_buffer_pool_size = 2816M", "read_buffer_size = 256K"} {
		if !strings.Contains(cnf, want) {
			t.Errorf("cnf sem %q:\n%s", want, cnf)
		}
	}
	if strings.Contains(cnf, "innodb_change_buffering") {
		t.Error("8.4 não deveria ter innodb_change_buffering")
	}
}
