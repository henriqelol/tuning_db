<div align="center">

# 🐬 tunning_db

**Diga o tamanho da máquina e receba um `my.cnf` de MySQL pronto para usar.**

[![CI](https://github.com/henriqelol/tunning_db/actions/workflows/ci.yml/badge.svg)](https://github.com/henriqelol/tunning_db/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/go-1.22%2B-00ADD8?logo=go&logoColor=white)
![MySQL](https://img.shields.io/badge/MySQL-8.0%20%7C%208.4-4479A1?logo=mysql&logoColor=white)
![Docker](https://img.shields.io/badge/docker-distroless-2496ED?logo=docker&logoColor=white)
[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)

</div>

---

O MySQL vem configurado para rodar em qualquer lugar, ou seja, não vem otimizado para lugar nenhum: o `innodb_buffer_pool_size` padrão é de 128 MB, mesmo numa máquina com 64 GB de RAM. O **tunning_db** é uma API HTTP pequena e sem dependências que recebe **memória e vCPUs** e devolve os parâmetros recomendados, em JSON ou como arquivo `.cnf` pronto para `/etc/mysql/conf.d/`. Há também um playbook Ansible para aplicar o arquivo em vários servidores de uma vez.

## 🚀 Começando

### Com Docker

```bash
docker build -t tunning_db .
docker run --rm -p 8080:8080 tunning_db
```

### Com Go

```bash
go run .
```

A porta padrão é `8080`. Para mudar, defina `PORT`.

## 📡 API

### `POST /tune`

| Campo | Tipo | Obrigatório | Descrição |
|---|---|---|---|
| `memory_gb` | número | ✅ | Memória da máquina em GB (1 a 1024; aceita decimais, como `1.5`) |
| `vcpus` | inteiro | ✅ | Quantidade de vCPUs (1 a 256) |
| `db_version` | texto | | `8.0` (padrão) ou `8.4` |
| `db_type` | texto | | Apenas `mysql` (padrão) por enquanto |

**Resposta em JSON:**

```bash
curl -s -X POST http://localhost:8080/tune \
     -d '{"memory_gb": 4, "vcpus": 2}'
```

```json
{
  "input": { "memory_gb": 4, "vcpus": 2, "db_type": "mysql", "db_version": "8.0" },
  "params": {
    "max_connections": 100,
    "innodb_buffer_pool_size": "2816M",
    "innodb_buffer_pool_instances": 2,
    "innodb_change_buffering": "none",
    "innodb_flush_method": "O_DIRECT",
    "thread_cache_size": 9,
    "...": "..."
  }
}
```

**Resposta como arquivo `.cnf`** (com `?format=cnf` ou `Accept: text/plain`):

```bash
curl -s -X POST "http://localhost:8080/tune?format=cnf" \
     -d '{"memory_gb": 16, "vcpus": 4, "db_version": "8.4"}' -o tuning_db.cnf
```

```ini
# Gerado pelo tunning_db para MySQL 8.4, 16 GB de RAM e 4 vCPU(s)
[mysqld]
max_connections = 400
innodb_buffer_pool_size = 11392M
innodb_buffer_pool_instances = 4
innodb_flush_method = O_DIRECT
thread_cache_size = 12
read_buffer_size = 256K
slow_query_log = ON
...
```

**Erros** voltam como `{"error": "..."}`: `400` para JSON inválido ou campo desconhecido, `422` para valores fora da faixa.

### `GET /healthz`

Devolve `{"status": "ok"}`, útil para *health check* em Kubernetes ou num load balancer.

## 🧮 Como os valores são calculados

| Parâmetro | Regra |
|---|---|
| `innodb_buffer_pool_size` | 70% da RAM (50% em máquinas de até 2 GB), arredondado para baixo em múltiplos de 128 MB |
| `innodb_buffer_pool_instances` | 1 por vCPU, com pelo menos 1 GB de buffer pool por instância (máx. 64) |
| `max_connections` | 25 por GB de RAM, mínimo de 50 |
| `thread_cache_size` | `8 + max_connections / 100` (até 100), a mesma fórmula do *autosizing* do MySQL |
| `innodb_change_buffering` | `none` na 8.0; omitido na 8.4, onde já é o padrão e a variável está obsoleta |
| Demais | Valores fixos e conservadores (`O_DIRECT`, slow log ligado com 10 s, buffers por sessão de 256K–2M) |

As regras ficam em [`tuning/tuning.go`](tuning/tuning.go). São um ponto de partida sensato, não um substituto para observar a carga real: depois de aplicar, acompanhe o *hit ratio* do buffer pool e o slow log.

> ✅ Os arquivos gerados foram testados em servidores reais **MySQL 8.0.46** e **8.4.13**, que sobem sem erros nem avisos sobre as variáveis.

## 🔧 Aplicando com Ansible

```bash
curl -s -X POST "http://localhost:8080/tune?format=cnf" \
     -d '{"memory_gb": 8, "vcpus": 4}' -o tuning_db.cnf

ansible-playbook -i "db1.exemplo.com,db2.exemplo.com," ansible/apply_tuning.yaml \
     -e cnf_file=$PWD/tuning_db.cnf -e remote_user=ubuntu
```

O playbook copia o arquivo para `/etc/mysql/conf.d/tuning_db.cnf` (com backup do anterior) e reinicia o MySQL **só se o arquivo mudou**. Use `-e service_name=mysqld` em distribuições onde o serviço tem outro nome.

## 📁 Estrutura

```
tunning_db/
├── main.go               # servidor HTTP
├── api/                  # rotas, validação da requisição e respostas
├── tuning/               # regras de cálculo e geração do .cnf
├── ansible/
│   └── apply_tuning.yaml # aplica o .cnf em servidores
└── Dockerfile            # build multi-stage, imagem distroless sem root
```

## 🛠️ Desenvolvimento

```bash
go test ./...      # testes
go vet ./...       # análise estática
gofmt -l .         # formatação
```

O CI roda tudo isso e o build da imagem Docker em cada pull request.

## 🗺️ Próximos passos

- [ ] Tipo de disco (`ssd`/`hdd`) para calibrar `innodb_io_capacity`
- [ ] Perfil de carga (OLTP, analítico) ajustando buffers por sessão
- [ ] Suporte a PostgreSQL
- [ ] Modo CLI, sem precisar subir a API

## 🤝 Contribuindo

Ideias e PRs são bem-vindos! Abra uma [issue](https://github.com/henriqelol/tunning_db/issues) ou mande um PR.

## 📄 Licença

Distribuído sob a licença [MIT](LICENSE).
