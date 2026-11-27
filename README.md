# Smart Search Service - Go Microserviço

Microserviço em Go para busca inteligente com fuzzy matching. Processa buscas de produtos e filtragem de uma API REST.

## 📋 Pré-requisitos

- Go 1.21+
- SQLite3
- Docker (opcional)

## 🚀 Instalação Local

### 1. Instalar dependências

```bash
cd smart-search-service
go mod download
```

### 2. Configurar variáveis de ambiente

```bash
cp .env.example .env
```

Edite o `.env` com suas configurações:
```
PORT=8080
DATABASE_URL=../prisma/dev.db
CORS_ORIGIN=http://localhost:3000
```

### 3. Rodar localmente

```bash
go run .
```

O serviço estará disponível em `http://localhost:8080`

## 🐳 Rodar com Docker

### Build e run

```bash
docker-compose up --build
```

### Apenas run

```bash
docker-compose up
```

## 📡 Endpoints da API

### Health Check
```bash
GET /health
```

Resposta:
```json
{
  "status": "ok"
}
```

### Busca Inteligente (POST)

```bash
POST /api/search
Content-Type: application/json

{
  "query": "parabrisa",
  "limit": 50
}
```

Resposta:
```json
{
  "results": [
    {
      "id": "123",
      "name": "Pára-Brisa Dianteiro",
      "proCodigo": "PARA-001",
      "brand": "Original",
      "score": 95.5,
      "startsWithQuery": false,
      "containsQuery": true
    }
  ],
  "total": 1,
  "query": "parabrisa"
}
```

### Busca Inteligente (GET)

```bash
GET /api/search?q=parabrisa&limit=50
```

Recortes opcionais, aplicados **antes** do `limit` (no POST, campos `categoria`
e `marca` do corpo):

| Parâmetro   | O que faz                                                        |
|-------------|------------------------------------------------------------------|
| `categoria` | id de `products."categoryId"`; em `produtos_carros`, pelo código |
| `marca`     | trecho da marca, sem distinguir caixa                            |

```bash
GET /api/search?q=palio&limit=500&categoria=<id-da-categoria>
```

Sem isso, "PALIO" + categoria P/BRISA devolvia zero no portal: os 500 melhores
para "PALIO" eram outras peças, e o filtro vinha depois do corte.

#### Busca pela aplicação (`products_aplicacao`)

- Uma peça entra "só pela aplicação" quando **uma mesma linha** de aplicação
  dela, junto com a descrição/código do produto, cobre todas as palavras.
  "saveiro 2010" não casa uma peça com `Saveiro | 1997-1999` e
  `Gol | 2008-2013` (linhas diferentes).
- Ano digitado (4 dígitos, 1950 até o ano que vem) casa pela **faixa** do
  último trecho da linha (`2001-2003, 2005` cobre 2002 e 2005, não 2004) e
  também como texto ("Peugeot 2008").
- As aplicações ficam num índice em memória (sem acento, caixa alta),
  carregado ao subir e recarregado a cada 10 min; se a recarga falha, o
  índice anterior continua.
- Cada item da resposta traz `so_aplicacao` (bool). Quando `true`, traz também
  `aplicacao_texto` (a linha que fez a peça entrar, a primeira em ordem
  alfabética) e `aplicacao_outras` (quantas outras linhas também serviriam).
  Quem casa direto vem antes; filtros valem para os dois grupos e o `limit`
  vale POR grupo (até `limit` diretos + até `limit` só pela aplicação).

### Listar Todos os Produtos

```bash
GET /api/products?limit=100
```

### Obter Detalhes de Produto

```bash
GET /api/products/:id
```

## 🧪 Testar com curl

```bash
# Health check
curl http://localhost:8080/health

# Buscar por query
curl http://localhost:8080/api/search?q=pneu

# Buscar com POST
curl -X POST http://localhost:8080/api/search \
  -H "Content-Type: application/json" \
  -d '{"query":"parabrisa","limit":10}'
```

## 🔧 Recursos

- ✅ Fuzzy Matching com Levenshtein Distance
- ✅ Token-based Matching
- ✅ Normalização de texto (acentos, espaços)
- ✅ Scoring inteligente
- ✅ Suporte a CORS
- ✅ Conexão com SQLite
- ✅ Docker ready
- ✅ Error handling

## 📊 Algoritmo de Busca

1. **Normalização**: Remove acentos, converte para maiúscula, normaliza espaços
2. **Busca Inicial**: Busca no banco com LIKE para pré-filtrar
3. **Scoring**: Calcula score baseado em:
   - Prefix matching (começa com a query)
   - Substring matching (contém a query)
   - Fuzzy matching com Levenshtein
   - Token set ratio
   - Token sort ratio
4. **Ordenação**: Ordena por score, depois por startsWithQuery, depois por containsQuery
5. **Filtragem**: Remove resultados abaixo do threshold (2.0)

## 🔤 Abreviações (`Abreviações.xlsx`)

O cadastro escreve `P/BRISA`, `P/CHOQUE`, `DIANT.`, `C/DESEMB`; o comprador
digita `parabrisa`, `para-brisa`, `para choque`, `dianteiro`. A planilha
`Abreviações.xlsx` (colunas **Prefixo** → **Termo**) ensina o serviço a ler as
duas coisas como a mesma palavra. Ela é carregada no arranque
(`ABREVIACOES_PATH`, padrão `Abreviações.xlsx`); sem o arquivo, o serviço sobe
com um dicionário embutido mínimo e avisa no log.

O que a busca passa a entender (ver `abreviacoes.go`):

| Digitado           | Entendido como            | Procura no banco por                          |
|--------------------|---------------------------|-----------------------------------------------|
| `p/brisa gol`      | PARA-BRISA + GOL          | `P/BRISA`, `PARABRISA`, `PARA-BRISA`, `PARA BRISA` + `GOL` |
| `parabrisa`        | PARA-BRISA                | idem                                          |
| `para brisa`       | PARA-BRISA (uma palavra)  | idem                                          |
| `parabrisagol`     | PARA-BRISA + GOL (colada) | idem                                          |
| `diant.p/lama`     | DIANTEIRO + PARALAMA      | `DIANT`, `DT`, … + `P/LAMA`, `PARALAMA`, …    |
| `dianteiros`       | DIANTEIRO (plural)        | `DIANT`, `DT`, `DIANTEIRO`, …                 |

- Entre palavras é **E** (todas precisam casar); dentro de uma palavra é **OU**
  (qualquer grafia serve).
- Formas de até 3 letras (`LE`, `DT`, `C/`) só casam palavra inteira — num
  `LIKE` solto, `LE` casaria LENTE, VOLANTE, PALHETA.
- A planilha é mantida à mão e tem o mesmo prefixo com grafias diferentes do
  termo (`PARA BRISA` / `PARA-BRISA`), erros de digitação (`DINATEIRO`) e
  acentos perdidos. O carregador funde esses casos num grupo só; prefixos com
  dois sentidos de verdade (`PTA` = PRETA e PORTA) ficam separados, e vale a
  primeira linha.
- No modo `fuzzy`, busca e descrição são traduzidas para o mesmo vocabulário
  antes do Levenshtein — a abreviação deixa de contar como erro de digitação.

Para conferir como uma busca foi lida, sem olhar produto:

```bash
curl "http://localhost:8080/api/interpretar?q=p/brisa%20gol"
```

Testes do dicionário: `go test ./...` (`abreviacoes_test.go`).

## 🔗 Integração com Frontend (Next.js)

Exemplo de chamada no React/Next.js:

```typescript
const searchProducts = async (query: string) => {
  const response = await fetch('http://localhost:8080/api/search', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      query,
      limit: 50,
    }),
  });
  
  return response.json();
};
```

## 🛠️ Desenvolvimento

### Build binário

```bash
go build -o smart-search-service
```

### Rodar testes (quando adicionados)

```bash
go test ./...
```

## 📝 Notas

- O banco de dados é aberto em modo read-only
- O score máximo é 100
- Limite máximo de resultados é 500 (por segurança)
- O threshold mínimo de score é 2.0

## 📚 Dependências

- `gin-gonic/gin` - Framework HTTP
- `mattn/go-sqlite3` - Driver SQLite
- `jinzhu/gorm` - ORM (importado mas não essencial)
- `joho/godotenv` - Carregador de .env

## ⚙️ Variáveis de Ambiente

| Variável | Default | Descrição |
|----------|---------|-----------|
| `PORT` | 8080 | Porta do servidor |
| `DATABASE_URL` | ../prisma/dev.db | Caminho do banco SQLite |
| `CORS_ORIGIN` | http://localhost:3000 | Origem CORS permitida |

## 📄 Licença

Developed by Develop-Ac
