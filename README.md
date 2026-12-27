# API de Busca (Go) — salões do Google Maps

Recebe filtros, valida, consulta o Google Maps ao vivo e devolve **cards prontos** (fotos, endereço, telefone, site, nota, horários).
Sem banco, sem dependências externas: um binário e um `.env`.

## Rodar
```
copy .env.example .env      (coloque GOOGLE_PLACES_API_KEY)
go run ./cmd/api            (porta 8100)
```

## Buscar — `GET /v1/buscar`
| Parâmetro | Exemplo | Regra |
|---|---|---|
| `q` | `barbearia` | opcional (padrão: salão de cabeleireiro), até 100 caracteres |
| `nome` | `Confraria da Barba` | salão específico, até 100 |
| `cidade` + `estado` | `Campinas` + `SP` | UF válida |
| `bairro` | `Cambuí` | exige cidade (ou lat/lng) |
| `endereco` | `Rua Padre Almeida 238` | exige cidade (ou lat/lng) |
| `cep` | `13025-000` | formato válido |
| `lat` + `lng` | `-22.99` + `-47.05` | sempre juntos; vírgula decimal aceita |
| `raio` | `2000` | metros, 100–50000 (padrão 5000). Se informado, só devolve o que está dentro dele |
| `ordenar` | `distancia` / `relevancia` | `distancia` exige lat/lng (é o padrão quando há lat/lng) |
| **`limite`** | `5` | 1–60 (padrão 10) |
| `fotos` | `3` | fotos por card, 0–8 (padrão 3) |
| `foto_largura` | `600` | 100–1600 px |

É preciso informar **pelo menos** `cidade`, `cep` ou `lat`+`lng`. Erros voltam juntos, de uma vez:
```json
{"erro":"parâmetros inválidos","detalhes":{"limite":"deve estar entre 1 e 60","estado":"use a sigla de um estado brasileiro (ex.: SP)"}}
```

### Como a busca é feita
- Só `lat`+`lng` (sem texto) e `limite` ≤ 20 → busca por **proximidade** do Google (os mais próximos, dentro de `raio`).
- Qualquer outro caso → busca por **texto** (`"barbearia em Cambuí, Campinas - SP"`), com viés para a localização e ordenação por distância feita aqui.
- Cada 20 resultados pedidos = 1 requisição ao Google (máx. 3). Ordenar por distância com texto usa 1 página a mais.

### Resposta
```json
{"quantidade":2,"limite":5,"modo":"texto","consulta":"barbearia em Campinas - SP",
 "resultados":[{
   "place_id":"ChIJ...","nome":"Barbearia Cambuí","endereco":"R. Dr. Diogo Prado, 335 - Cambuí, Campinas - SP",
   "bairro":"Cambuí","cidade":"Campinas","estado":"SP","latitude":-22.89,"longitude":-47.05,"distancia_m":850,
   "telefone":"(19) 3254-5554","telefone_internacional":"+55 19 3254-5554","site":"https://...","google_maps_url":"https://maps.google.com/?cid=...",
   "categoria":"Barbearia","avaliacao":4.9,"total_avaliacoes":984,"aberto_agora":true,"horarios":["segunda: 09:00–19:00"],
   "fotos":[{"url":"https://api.../v1/foto?ref=...&w=600&exp=...&sig=...","largura":1448,"altura":1086,
             "autores":[{"nome":"Barbearia Cambuí","url":"https://maps.google.com/maps/contrib/..."}]}]}],
 "atribuicao":{"texto":"Dados e fotos: Google Maps","aviso":"..."}}
```
`distancia_m` só aparece quando você manda lat/lng. Campos que o Google não tem simplesmente não vêm.

## Outras rotas
- `GET /v1/lugar/{place_id}?fotos=8&foto_largura=800` — um estabelecimento (página de detalhes).
- `GET /v1/foto?...` — serve a imagem. **Só aceita os links assinados** que vêm nas respostas (valem 6h): use direto em `<img src="...">`.
- `GET /saude`.

## Exemplos (Windows `cmd`)
```
curl "http://localhost:8100/v1/buscar?cidade=Campinas&estado=SP&q=barbearia&limite=5"
curl "http://localhost:8100/v1/buscar?lat=-22.9056&lng=-47.0608&limite=10"
curl "http://localhost:8100/v1/buscar?nome=Confraria%20da%20Barba&cidade=Campinas&estado=SP&limite=1"
curl "http://localhost:8100/v1/buscar?cidade=Campinas&estado=SP&bairro=Cambu%C3%AD&limite=5&ordenar=relevancia"
```
Com `API_KEYS` definido, acrescente `-H "X-Api-Key: SUA_CHAVE"`.

## Segurança e custo
- A chave do Google fica só aqui. **Chame esta API pelo backend do seu site** (a `API_KEYS` não deve ir no JavaScript do navegador). Se precisar chamar do navegador, restrinja `CORS_ORIGENS` e use limites baixos.
- Rate limit por IP (busca e fotos separados). `limite` tem teto (`LIMITE_MAX`).
- Links de foto são assinados e expiram: ninguém usa a API de fotos sem ter feito uma busca.
- Cada foto exibida é uma requisição cobrada pelo Google; por isso o padrão é 3 fotos e `loading="lazy"` no site ajuda.
- Esta API pede telefone, site, nota e horários (faixa de preço mais alta do Google). Defina alerta de orçamento no Google Cloud.

## Regras do Google (leia antes de publicar)
- **Não armazene** nome, endereço, telefone, fotos etc. Guarde só o `place_id` (e consulte de novo quando precisar).
- **Exiba a atribuição** "Google Maps" (logo oficial, quando possível) e o **crédito do autor** sob cada foto (`fotos[].autores`).
- Releia a política atual da Places API; este projeto não substitui a leitura dos termos.

## Estrutura
```
cmd/api/main.go                      entrada
internal/config, httpx, router       infraestrutura
internal/modules/busca/              params.go (validação) · google.go · service.go · fotourl.go · handlers.go · routes.go
```
Testes (`go test ./...`): validação, montagem da busca e **ponta a ponta contra um Google falso** (cards, ordem por distância, paginação, raio, proximidade, fotos assinadas, chave de API, erros sem vazar detalhe, rate limit).
