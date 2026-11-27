package main

import (
	"strings"
	"testing"
)

func TestSemCredenciais(t *testing.T) {
	casos := map[string]string{
		"postgres://usr:s3gr3d0@banco:5432/portal?sslmode=disable":   "postgres://banco:5432/portal?sslmode=disable",
		"postgres://usr:Ac@2025x@host:5555/intranet":                 "postgres://host:5555/intranet",
		"postgres://banco/portal?password=s3gr3d0&sslmode=disable":   "postgres://banco/portal?sslmode=disable",
		"host=banco user=usr password=s3gr3d0 dbname=portal":         "<conexão oculta>",
		"dev.db":                                                     "<conexão oculta>",
	}
	for entrada, esperado := range casos {
		got := semCredenciais(entrada)
		if got != esperado {
			t.Errorf("semCredenciais(%q) = %q, esperado %q", entrada, got, esperado)
		}
		if strings.Contains(got, "s3gr3d0") || strings.Contains(got, "2025x") {
			t.Errorf("senha vazou: %q", got)
		}
	}
}

func TestRodapeConsulta(t *testing.T) {
	simples := rodapeConsulta(false, "pro_codigo ASC", 7)
	if !strings.Contains(simples, "LIMIT $7") || strings.Contains(simples, "ROW_NUMBER") {
		t.Errorf("sem aplicação deveria ser LIMIT simples: %s", simples)
	}
	porGrupo := rodapeConsulta(true, "pro_codigo ASC", 7)
	for _, trecho := range []string{
		"PARTITION BY so_aplicacao ORDER BY pro_codigo ASC",
		"posicao <= $7",
		"ORDER BY so_aplicacao, pro_codigo ASC",
	} {
		if !strings.Contains(porGrupo, trecho) {
			t.Errorf("teto por grupo sem %q: %s", trecho, porGrupo)
		}
	}
	if strings.Contains(porGrupo, "LIMIT") {
		t.Errorf("teto por grupo não pode ter LIMIT único: %s", porGrupo)
	}
}
