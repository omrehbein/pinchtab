# Revisão crítica da simplificação do PinchTab

Data: 2026-12-05. Base de análise: main, 7f00f249aa3ad62a505ced33b9a2adc6a06688d4. Escopo: análise e documentação; nenhuma implementação.

Esta revisão complementa e corrige a [análise de impacto anterior](<2026-12-05-analise-impacto-simplificacao.md>). Havendo divergência sobre preservar código, testes ou recomendar bibliotecas, prevalecem as conclusões desta revisão. Não é um plano de implementação.

## 1. Conclusão crítica

**Há oportunidades reais, mas o maior erro seria migrar todo o código atual para uma biblioteca e carregar junto capacidades sem uso, adaptações históricas e testes que as mantêm artificialmente.**

| Ponto reavaliado | Conclusão atual | Confiança e limite |
|---|---|---|
| Código sem consumidores de produção encontrados | Remover o ramo desnecessário é melhor que migrá-lo. Foram encontrados registrador HTTP antigo, dois métodos de proxy do cliente e capacidade de schema sem catálogo publicado. | Evidência estática forte no recorte; não houve grafo semântico completo nem execução. |
| Transporte HTTP/WebSocket | ReverseProxy continua sendo a melhor candidata entre as alternativas pesquisadas. Deve substituir mecânica, não legitimar todas as opções atuais. | Alta sobreposição funcional; equivalência do adaptador ainda não demonstrada. |
| API genérica de reescrita | Restringir ao uso real de cabeçalhos. Não há consumidor de produção encontrado que reescreva método, URL, corpo ou Host por esse callback. | Confirmado pelo inicializador atual de produção; contrato futuro não é necessidade presente. |
| Testes do proxy | O rótulo “regressão” não justifica preservação. Há duplicatas, testes estruturais e testes de contratos sem uso a retirar. | Inventário individual abaixo; quantidade de funções antigas não equivale à economia líquida da suíte. |
| Configuração / Koanf | Maior superfície não prova maior ganho. Primeiro eliminar representação redundante e capacidade antecipada. Koanf ainda não tem redução líquida demonstrada. | Candidata parcial; não recomendada como adoção automática. |
| Validação MCP / mcp-go | Reaproveitamento promissor do SDK instalado, mas schemas e handlers atuais divergem. Não basta habilitar duas opções. | Recurso confirmado em v1.0.0; contrato de aliases/coerção precisa ser decidido. |
| Sessões / SCS | Não há demonstração de que SCS com armazenamento e adaptações resulte menor que o Manager atual. | Recomendação de substituição fica suspensa; necessidades de autorização são atuais. |
| Persistência e grants | Consolidar só o mecanismo realmente repetido. Não inventar um framework, banco ou segunda tabela para esconder a duplicação. | Ganho localizado; sem prova de equivalência de todas as superfícies. |

Não foram alterados produção, testes, dependências, configuração, dados de sessão ou serviços. Não houve build, execução de testes, benchmark, commit ou push.

## 2. Critério de decisão: necessidade antes de teste

Um teste é evidência de um comportamento exercitado, não prova de que esse comportamento ainda é necessário. Comentários, nomes como “regression” e uma suíte aprovada não estabelecem demanda atual.

A análise separa quatro situações:

1. **Capacidade sem entrada de produção encontrada:** candidata a sair com testes e auxiliares exclusivos. Uma chamada dentro de outra função órfã não prova uso.
2. **Capacidade antecipada:** existe algoritmo, mas os dados e consumidores atuais não utilizam a variação. Não adicionar biblioteca para eternizá-la.
3. **Mecânica delegada:** sai a implementação própria; testes de detalhes internos não precisam ser portados para testar a biblioteca novamente.
4. **Resultado atual do produto:** preservar a necessidade demonstrada, sem congelar função, assinatura, ordem interna, arquivo, constante ou teste existente.

“Manter resultado” neste documento permite substituir, reunir ou remover o teste antigo quando outra verificação suficiente cobre o resultado. “Excluir” descreve o destino recomendado na simplificação, não uma exclusão realizada. Ausência de consumidores foi investigada por ocorrências textuais, leitura dos chamadores e ligação com entradas registradas; não é alegada prova semântica universal.

## 3. Proxy: corrigir o mapa de código vivo antes de migrar

### 3.1. Caminho que realmente chega à aplicação

A [seleção da estratégia e seu registro](<../../internal/server/server.go#L222-L240>) chegam às [rotas da estratégia simple](<../../internal/strategy/simple/simple.go#L44-L59>), aos [helpers de fluxo de proxy](<../../internal/strategy/proxy_flow.go#L15-L48>) e ao [encaminhamento do orchestrator](<../../internal/orchestrator/proxy.go#L124-L160>), que chama Forward.

Esse caminho justifica encaminhar requisições reais, autenticar a instância escolhida, registrar atividade e tratar respostas. **Não justifica preservar automaticamente o wrapper HTTP antigo.**

O [screencast](<../../internal/orchestrator/proxy.go#L201-L235>) é outra entrada real e chama ProxyWebSocket diretamente. Uma substituição só dentro de Forward deixaria o túnel manual ainda ativo.

### 3.2. Ramo HTTP antigo sem entrada encontrada

A busca por RegisterDefaultProxyRoutes, inclusive sem parênteses para localizar referências como valor, encontrou apenas sua [definição](<../../internal/server/helpers.go#L104-L125>). As chamadas de proxy.HTTP nesse registrador não demonstram alcance a partir da aplicação.

A [lista DefaultProxyShorthands](<../../internal/server/helpers.go#L89-L101>) é consumida pelo registrador e pelo [teste da lista contra o catálogo](<../../internal/server/helpers_test.go#L37-L57>). Esse teste pode manter uma lista órfã aparentemente importante.

**Destino recomendado:** retirar registrador e lista se a verificação final de usos confirmar esse estado; retirar também o [wrapper HTTP](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L185-L198>) e seus testes exclusivos. Encaminhamento normal deve ser observado em Forward ou nas rotas ativas, não artificialmente mantido no wrapper.

Não transportar como requisitos permanentes a regra particular de fallback de query nem a preservação do bearer de entrada apenas porque o wrapper órfão as aceita. A rota ativa seleciona a credencial da instância.

### 3.3. Dois proxies do cliente sem consumidores de produção encontrados

As buscas por ProxyWithTabID e ProxyToTab retornaram definições, comentários e testes, sem chamada de produção nem declaração de interface correspondente encontrada. Os corpos estão em [bridge_client.go:173–252](<../../internal/instance/bridge_client.go#L173-L252>).

**Destino recomendado:** tratar os dois métodos como candidatos fortes à remoção, não como dois novos consumidores a migrar. O restante de BridgeClient tem requisições tipadas e não entra nessa exclusão.

O [arquivo de testes dos dois métodos](<../../internal/instance/bridge_client_proxy_headers_test.go#L1-L198>) contém cinco testes e três helpers exclusivos confirmados por busca. Se ambos os métodos saírem, o arquivo inteiro pode sair. Não há razão para mover cobertura de uma API interna abandonada para a nova solução.

### 3.4. Capacidade ampla mantida apenas por testes

O único inicializador de RewriteRequest encontrado em produção é o [callback do orchestrator](<../../internal/orchestrator/proxy.go#L139-L150>): propaga metadados e autenticação por cabeçalhos. Reescrever método, caminho, query, corpo e Host aparece nos testes, não nesse consumidor.

**Destino recomendado:** restringir a responsabilidade ao que o consumidor usa. Isso permite retirar suporte a substituição arbitrária de corpo/Host, comparação entre URL anterior e reescrita e a marcação inboundRequestBody, em vez de recriar toda essa API sobre ReverseProxy.

Isso não elimina envio normal de corpo, método, query ou Host de destino. Uma ação POST precisa continuar enviando seu payload. O que não tem necessidade demonstrada é um callback genérico que possa alterar qualquer campo depois de selecionar o destino.

A seleção e autorização do destino final continuam necessárias. **Revalidar uma URL mutável não precisa sobreviver se a possibilidade de mutação desaparecer.** Tampouco precisa sobreviver um teste que conta quantas vezes a validação foi chamada.

## 4. Transporte: o que sai e o que continua necessário

| Componente atual | Destino crítico | O que não deve ser carregado sem necessidade |
|---|---|---|
| [Túnel manual WebSocket](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy_ws.go#L21-L102>) | Delegar abertura/transporte, upgrade e cópia bidirecional à biblioteca padrão. Unificar também a entrada direta do screencast. | net.Dial/tls.Dial, escrita manual do handshake, goroutines/canais de cópia e fechamento próprios. |
| [Laço HTTP de leitura/escrita/flush](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L160-L174>) | Delegar streaming a ReverseProxy com comportamento de flush definido. | Buffer e laço manual apenas para reproduzir a biblioteca. |
| [Reconstrução de request e envio](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L103-L138>) | Usar a requisição de saída da biblioteca; manter somente transformação usada pelo produto. | Nova requisição reconstruída a partir da anterior e reparos decorrentes dessa reconstrução. |
| [inboundRequestBody](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L251-L253>) | Candidato à retirada com o contrato amplo de troca de corpo. | Preservar um marcador porque testes antigos esperam distinguir corpos substituídos. |
| [copyRequestHeaders](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L237-L249>) | Retirar a cópia genérica própria; aplicar apenas política local sobre os headers de saída. | Reimplementar hop-by-hop da biblioteca; confundir isso com a remoção necessária de Cookie e metadados não autorizados. |
| [Cabeçalho intermediário de autorização WS](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy_ws.go#L104-L144>) | Candidato a desaparecer: credencial do backend pode ser aplicada na preparação da saída, depois de descartar a credencial não confiável. | Manter constante, setter e promoção de header exclusivamente para atender seus testes. |
| [Detecção local de WebSocket](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L228-L235>) | Retirar como seletor de motor de transporte. Uma distinção mínima só se ainda necessária à política. | Exigir um helper separado e seu teste unitário para reproduzir a detecção da biblioteca. |
| [DefaultClient e Options.Client](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L18-L29>) | Rever representação: ReverseProxy usa RoundTripper. O fallback fica especialmente questionável após retirar o wrapper órfão. | Manter objeto só para testar que não é nil ou tem uma constante. Não apagar o cliente compartilhado do orchestrator, usado também em health e lifecycle. |
| [PropagateHeaders no Forward](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L75>) e [no callback](<../../internal/orchestrator/proxy.go#L140>) | São aplicações consecutivas da mesma propagação no caminho atual. Pode haver um único responsável. | Duplicar por precaução; conservar outra chamada necessária a uma entrada distinta não é duplicação automaticamente. |

### 4.1. Resultados que têm consumidores atuais

- **Credencial e instância corretas.** A [autenticação da instância](<../../internal/orchestrator/proxy.go#L316-L343>) tem vários consumidores além do proxy. Não eliminar a função inteira ao remover o header intermediário WS.
- **Atividade, vínculo e cache de abas.** O [callback de resposta](<../../internal/orchestrator/proxy.go#L411-L449>) registra abas criadas, vínculos de sessão/agente e invalida cache. Isso não é um evento abstrato sem consumidor.
- **Metadados de falha.** [recordProxiedFailureReason](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L200-L216>) abastece observabilidade, inclusive quando uma operação em lote retorna HTTP 200 com falha de negócio. A [verificação entre processos](<../../internal/handlers/multistep_failure_test.go#L279-L309>) descreve o efeito concreto.
- **Correlação e headers de resposta.** A [política compartilhada](<../../internal/httpx/proxyheaders.go#L62-L100>) evita duplicar identidade e headers da cadeia externa. Não confundir resultado com a exigência estrutural de remover e reinserir um item em um mapa.
- **Cancelamento e revogação em stream.** A autorização precisa continuar eficaz depois do upgrade. Não é necessário preservar os canais e goroutines antigos para preservar esse resultado.

O [enriquecimento pelo corpo JSON](<../../internal/orchestrator/proxy.go#L391-L408>) extrai TabID e URL. O header atual cobre TabID, mas não demonstra substituição completa da URL. Por isso o buffer de até 64 KiB tem consumidor; não foi provado descartável. Seu hook genérico pode ser estreitado. O mesmo enriquecimento é usado no [fluxo de abertura de aba](<../../internal/orchestrator/handlers_tabs.go#L77-L79>), portanto não apagar a função compartilhada por causa da migração do transporte.

### 4.2. Diferenças que impedem chamar a troca de transparente

| Tema | Evidência e julgamento |
|---|---|
| Timeout | O [orchestrator](<../../internal/orchestrator/orchestrator.go#L179-L185>) usa http.Client com [135 segundos](<../../internal/httpx/httpx.go#L25-L27>) de orçamento total. Copiar somente Transport perde esse timeout. Timeout de cabeçalhos não é equivalente ao prazo total. Não impor o mesmo prazo a WS sem decidir a duração desejada da sessão longa. |
| Redirect | O caminho atual usa Client.Do; o cliente inicializado não configura CheckRedirect. AllowedURL valida seleção/reescrita, mas não é chamado por Client.Do a cada redirect. O comentário no orchestrator que afirma validação por salto não é implementação dessa garantia. ReverseProxy usa RoundTrip e devolve 3xx. Preservar follow automático não foi demonstrado como requisito; há mudança observável a explicitar. Não houve reprodução de exploração nem auditoria completa. |
| Header de encaminhamento | Rewrite remove Forwarded e X-Forwarded-* antes do callback; Director pode preencher X-Forwarded-For. Escolher o caminho inadequado pode reintroduzir exposição que hoje se pretende evitar. Cookie, X-Real-IP e autorização continuam decisões locais. |
| URL e query | SetURL junta caminhos e queries; o target atual já pode ser a URL final. Uso automático pode duplicar caminho/query. Rewrite também limpa parâmetros malformados por padrão. Não prometer equivalência sem confrontar URLs reais e o contrato desejado. |
| Upgrade | ReverseProxy valida upgrade e resposta 101; o helper atual verifica apenas Upgrade:websocket e faz túnel de bytes. Suporte genérico do Go também não autoriza expor protocolos adicionais como h2c. O produto precisa continuar definindo quais upgrades aceita. |
| Streaming | FlushInterval permite delegar flush, mas resposta finita, SSE e WS têm ciclos distintos. A biblioteca trata erros de cópia de forma diferente do laço atual que interrompe leitura silenciosamente. Preservar o defeito histórico não é objetivo. |
| Respostas e callbacks | ModifyResponse roda antes da cópia da biblioteca. É preciso observar metadados internos antes de removê-los da resposta pública; não duplicar headers da cadeia externa. Ler o corpo exige recolocá-lo para entrega. Não afirmar que o momento de OnResponse atual é preservado automaticamente. |
| Erros | O status 502 da biblioteca não garante o formato JSON/problem details esperado pelo PinchTab. ErrorHandler é adaptação legítima; reproduzir mensagens internas nunca consumidas precisa de justificativa própria. |
| Cancelamento | A fonte oficial possui fechamento no contexto do upgrade, mas isso não prova ligação com os wrappers de sessão locais. O efeito de revogação deve ser observado na rota ativa; a contagem de goroutines antigas não define a solução. |

### 4.3. Alternativas revisitadas

A [pesquisa comparativa anterior](<2026-12-05-analise-impacto-simplificacao.md#132-alternativas-e-adequação>) já examinou Oxy, fasthttp-reverse-proxy, goproxy, Caddy e coder/websocket. Esta revisão não afirma que todas foram reavaliadas integralmente em nova versão.

Oxy acrescenta componentes sem necessidade atual demonstrada sobre a mesma base; Caddy cria integração operacional; fasthttp troca o modelo net/http; goproxy tem foco distinto; uma biblioteca de mensagens WebSocket não elimina o transporte HTTP. Nenhum ganho novo identificado muda a preferência pela biblioteca padrão. **A alternativa que ficou mais forte foi remover código sem uso antes da substituição**, não instalar outro pacote.

A dependência gobwas/ws continua usada em [screencast](<../../internal/handlers/screencast.go#L10-L11>) e [comunicação da bridge](<../../internal/bridge/console_domain_fallback.go#L13-L14>). Não contabilizar sua remoção.

## 5. Inventário crítico dos testes do proxy

Foram lidas as 26 funções Test dos cinco arquivos do pacote e os oito testes repetidos nas estratégias. A tabela classifica **funções existentes**, não promete o número final de testes ou linhas. Os resultados preservados podem ser reunidos em menos casos úteis.

Legenda: **E** excluir o teste antigo na simplificação indicada; **C** consolidar em contrato ativo; **R** reorientar o objeto verificado; **M** manter resultado necessário sem congelar implementação.

### 5.1. Pacote proxy: 26 funções

| Teste e evidência | Destino | Justificativa crítica |
|---|---|---|
| [TestHTTP_ForwardsRequest](<../../internal/proxy/proxy_test.go#L26>) | C | Encaminhamento vivo deve ser exercitado por Forward/rota ativa; o wrapper órfão não precisa ficar. |
| [TestHTTP_ForwardsQueryParams](<../../internal/proxy/proxy_test.go#L45>) | C | Observar query da rota real; não eternizar fallback exclusivo de HTTP. |
| [TestHTTP_UnreachableReturns502](<../../internal/proxy/proxy_test.go#L64>) | R | Verificar erro de produto, não só status nem suposição ambiental de localhost:1. |
| [TestHTTP_CopiesResponseHeaders](<../../internal/proxy/proxy_test.go#L74>) | C | X-Custom genérico não precisa de teste separado da cópia da biblioteca. |
| [TestHTTP_StripsSensitiveRequestHeaders](<../../internal/proxy/proxy_test.go#L93>) | R | O bearer preservado pelo wrapper não prova política de rota ativa. Testar credencial de destino e isolamento reais. |
| [TestHTTP_UsesSharedClient](<../../internal/proxy/proxy_test.go#L150>) | E | Existência da variável e igualdade de timeout não comprovam comportamento. |
| [TestIsWebSocketUpgrade](<../../internal/proxy/proxy_test.go#L159>) | E | Não conservar detector/helper para justificar a unidade. Upgrade útil pertence ao adaptador real. |
| [TestHTTP_DoesNotDoubleTheOuterChainsResponseHeaders](<../../internal/proxy/proxy_test.go#L181>) | M | Resultado abrange todos os headers de propriedade da cadeia externa; não apenas request ID. Migrar fronteira, não manter HTTP. |
| [TestHTTP_ForwardsABodyWithItsLength](<../../internal/proxy/proxy_test.go#L230>) | C | Payload íntegro tem consumidor. Proibição universal de chunking não foi demonstrada como requisito. |
| [TestHTTP_ForwardsAnEmptyBodyUnchunked](<../../internal/proxy/proxy_test.go#L243>) | C | Caso vazio pode integrar contrato normal; não manter shim só para representar vazio de um jeito antigo. |
| [TestFilterProxyWSHeaders_StripsSensitiveHeaders](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy_ws_test.go#L8>) | R | Observar o que chega ao backend no caminho WS, não o mapa retornado pelo filtro. |
| [TestFilterProxyWSHeaders_ForwardsExplicitBackendAuthorizationOnly](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy_ws_test.go#L43>) | R | Credencial correta é necessária; header intermediário não é contrato a perpetuar. |
| [TestAllowProxyWSHeader_OriginAndUserAgentAllowed](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy_ws_test.go#L59>) | E | Unidade booleana de lista; necessidade específica desses dois headers não demonstrada nesta revisão. Isso não autoriza retirá-los da produção sem análise do handshake real. |
| [TestSetProxyWSBackendAuthorization](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy_ws_test.go#L67>) | E | Setter de mecanismo intermediário; cobertura útil é a credencial recebida no backend. |
| [TestRewriteRequestReachesTheUpstreamOnTheHTTPPath](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/rewrite_request_hop_test.go#L52>) | E | Retirar com a reescrita ampla sem consumidor de produção encontrado; não retirar pass-through normal. |
| [TestRewriteRequestCanSetTheHostHeader](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/rewrite_request_hop_test.go#L81>) | E | Host arbitrário via callback não tem consumidor encontrado; Host correto do destino continua necessário. |
| [TestRewriteRequestHeadersStillReachTheUpstream](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/rewrite_request_hop_test.go#L98>) | C | Substituir X-Rewritten sintético por autenticação/metadados realmente utilizados. |
| [TestForwardWithoutARewriterIsUnchanged](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/rewrite_request_hop_test.go#L116>) | C | Sobrepõe envio normal; não é justificativa para manter a API de rewrite. |
| [TestARewriteThatMovesTheTargetIsGatedAgain](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/rewrite_request_hop_test.go#L143>) | R | Resultado útil é não alcançar destino não autorizado; não conservar mutação de URL apenas para esse cenário. |
| [TestARewriteThatKeepsTheTargetIsNotGatedTwice](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/rewrite_request_hop_test.go#L195>) | E | Conta chamadas internas e fixa micro-otimização; não comprova resultado necessário ao usuário. |
| [TestTheSameRequestIDIsLoggedByBothTheOuterServerAndTheInstance](<../../internal/proxy/request_id_hop_test.go#L64>) | M | Captura logs de dois lados; correlação tem consumidor atual. Pode reunir cenários gerado/fornecido e resposta. |
| [TestOneProxiedRequestIsTraceableByOneIDInBothLogs](<../../internal/proxy/request_id_hop_test.go#L141>) | C | Apesar do nome, usa middleware e echo de header, não captura logs; reunir seus casos com a prova anterior. |
| [TestForwardingTheRequestIDDoesNotWidenIntoAWholesaleCopy](<../../internal/proxy/request_id_hop_test.go#L179>) | C | Reunir isolamento e correlação na fronteira ativa, sem preservar wrapper. |
| [TestTheRequestIDIsForwardedByReAddingItRatherThanByLeavingTheStripList](<../../internal/proxy/request_id_hop_test.go#L227>) | E | Exige mapa/helper específicos e distingue implementações com mesmo resultado. O próprio comentário admite isso. |
| [TestAProxiedFailureCarriesItsReasonAcrossTheHop](<../../internal/proxy/failure_reason_hop_test.go#L48>) | M | Razão chega à observabilidade sem vazar na resposta pública; resultado atual, não apego ao transporte. |
| [TestAnUntrustedHopStripsTheReasonAtTheInstanceBoundary](<../../internal/proxy/failure_reason_hop_test.go#L64>) | M | Fronteira externa não recebe metadados internos, mantendo status; diferente do caso confiável. |

Classificação dos 26: **8 E, 9 C, 5 R e 4 M**. Os oito E incluem retiradas condicionadas à redução do contrato e da implementação; não significam oito testes removíveis deixando o comportamento antigo intacto.

### 5.2. Oito duplicatas removíveis sem adotar biblioteca

Em [simple](<../../internal/strategy/simple/simple_test.go#L67-L107>) e [autorestart](<../../internal/strategy/autorestart/autorestart_test.go#L362-L402>), TestProxyHTTP_ForwardsRequest, TestProxyHTTP_ForwardsQueryParams e TestProxyHTTP_UnreachableReturns502 chamam proxy.HTTP diretamente, sem exercitar a estratégia. São seis duplicatas; os dois testes de query nem conferem a query, apenas status 200.

Os dois TestStrategy_HandleTabs_NoInstances, em [simple](<../../internal/strategy/simple/simple_test.go#L181-L194>) e [autorestart](<../../internal/strategy/autorestart/autorestart_test.go#L349-L360>), também chamam o proxy com servidor simulado e verificam 200. Não exercitam ausência de instâncias. Não confundir esses nomes com cobertura verdadeira das estratégias.

Saem também os helpers exclusivos fakeBridge em [simple](<../../internal/strategy/simple/simple_test.go#L58-L65>) e [autorestart](<../../internal/strategy/autorestart/autorestart_test.go#L19-L26>). Os arquivos possuem outros testes e não devem ser apagados inteiros.

Inventário conjunto de 34 funções: **16 E, 9 C, 5 R e 4 M**. Não somar consolidação como exclusão sem considerar a cobertura substituta.

### 5.3. Adjacentemente, mais seis testes dependem dos ramos órfãos

| Candidato | Destino condicionado à retirada do ramo |
|---|---|
| [TestDefaultProxyShorthandsAreCatalogRoutes](<../../internal/server/helpers_test.go#L37-L57>) | Retirar com lista/registrador órfãos. Testar conformidade de lista sem consumidor não cria utilidade. |
| [TestProxyWithTabIDDoesNotDoubleTheOuterChainsResponseHeaders](<../../internal/instance/bridge_client_proxy_headers_test.go#L59>) | Retirar com o método sem uso encontrado. |
| [TestProxyToTabDoesNotDoubleTheOuterChainsResponseHeaders](<../../internal/instance/bridge_client_proxy_headers_test.go#L73>) | Retirar com o método sem uso encontrado. |
| [TestProxyToTabForwardsRequestHeadersButNotHopByHopOnes](<../../internal/instance/bridge_client_proxy_headers_test.go#L87>) | Não migrar política de API órfã para a rota ativa. |
| [TestBothBridgeHopsTellTheInstanceTheOuterChainsRequestID](<../../internal/instance/bridge_client_proxy_headers_test.go#L120>) | Retirar os dois subcasos junto aos dois métodos. |
| [TestProxyWithTabIDForwardsOnlyTheRequestID](<../../internal/instance/bridge_client_proxy_headers_test.go#L168>) | Retirar junto ao método. |

Os três helpers bridgeStub, assertOuterChainHeadersSurviveAlone e recorderWithOuterChainHeaders só tiveram usos encontrados no mesmo [arquivo](<../../internal/instance/bridge_client_proxy_headers_test.go#L13-L57>). São adicionais aos dois fakeBridge; não são cinco novos testes.

### 5.4. Testes estruturais que não podem vetar remoção

- O [censo de autenticação do cliente](<../../internal/instance/bridge_client_auth_test.go#L66-L110>) exige que a exceção proxyReq continue aparecendo no fonte. Apagar métodos mortos faz a exceção ficar obsoleta; ajustar/retirar a exigência, não ressuscitar métodos.
- O [censo de streams](<../../internal/handlers/middleware_stream_auth_test.go#L222-L244>) exige o arquivo proxy/proxy_ws.go; seu [teste](<../../internal/handlers/middleware_stream_auth_test.go#L293-L326>) procura padrões textuais e presença do nome de middleware. Isso não prova que cada rota esteja protegida. Não manter um Hijack manual só para o censo encontrar. A cobertura de revogação deve alcançar a entrada de stream realmente usada.
- A [exceção de nome de header](<../../internal/api/types/headers_census_test.go#L27-L39>) deve acompanhar a retirada do header intermediário. Não justifica conservá-lo.
- [TestApplyInstanceAuthDropsClientSuppliedWSAuthorization](<../../internal/orchestrator/proxy_ws_auth_test.go#L16-L47>) protege uma necessidade atual, mas observa o header intermediário. Reorientar para a credencial do backend; sem token configurado, uma credencial fornecida pelo cliente não deve ser promovida inadvertidamente.

Não há handshake WS ponta a ponta nos cinco arquivos de testes do pacote: os quatro testes de WS verificam helpers. Preservar essa suíte inteira não provaria equivalência do novo transporte.

## 6. Configuração: não comprar uma biblioteca para conservar duplicações

### 6.1. Koanf não substitui todas as 2.560 linhas observadas

A soma anterior de 1.657 linhas de edição e 903 de representação é superfície, não economia. O [setter](<../../internal/config/editor_set.go#L16-L78>) mistura localização do campo e interpretação, como cookieSecure automático. O [getter efetivo](<../../internal/config/editor_get.go#L637-L673>) deriva valores. O [workflow de mutação](<../../internal/config/workflow/mutate.go#L26-L39>) é consumidor atual.

Koanf fornece caminhos, composição e decodificação. Não fornece automaticamente lista de campos editáveis, regras de negócio, valor efetivo, tratamento de vazio/null ou autorização da edição. Colocar um mapa Koanf ao lado dos mesmos switches seria aumento, não simplificação.

**Conclusão:** candidata para a parte mecânica, mas adoção não sustentada sem mostrar quais proprietários desaparecem. Uma consolidação pequena de metadados/acessores pode ser menor; isso não autoriza criar framework de reflexão ou gerador genérico.

### 6.2. Espelhos JSON e fidelidade histórica

Há representações próximas em [config_types.go](<../../internal/config/config_types.go#L267-L298>) e [config_file_json.go](<../../internal/config/config_file_json.go#L3-L47>), com conversões em [config_file_marshal.go](<../../internal/config/config_file_marshal.go#L11-L15>).

Distinguir omitido de false/zero pode alterar defaults e merece preservação semântica. Ordem histórica, estética e formato byte a byte não têm consumidor externo demonstrado nesta revisão. Não preservar structs espelhadas somente para satisfazer snapshots antigos.

Um modelo persistível único com encoding/json pode retirar cópias realmente redundantes. FileConfigFromRuntime continua sendo projeção de outra natureza: valor efetivo não equivale sempre à intenção persistida. Não declarar todo arquivo eliminável.

### 6.3. Capacidade antecipada de schema versionado

[publishedConfigSchemaVersions](<../../internal/config/config_file.go#L19-L22>) está vazio. A [seleção e comparação semver](<../../internal/config/config_file.go#L36-L107>) retorna hoje a URL de main para todas as versões. A chamada da inicialização não torna útil a variação que os dados atuais desativam.

O [teste de seleção](<../../internal/config/config_file_test.go#L176-L208>) inventa um catálogo publicado. Demonstra o algoritmo, não um requisito vigente. **Candidato concreto à simplificação sem biblioteca:** eliminar resolução antecipada, estado e testes exclusivos, mantendo a URL atual. Não retirar comparador de semver de outro pacote nem acrescentar dependência semver para esse caso.

A revisão não verificou releases externos; a conclusão refere-se ao catálogo efetivamente disponível nesta implementação.

### 6.4. Legado não é automaticamente lixo nem obrigação eterna

O [carregador](<../../internal/config/config_load.go#L77-L99>) ainda chama o [conversor legado](<../../internal/config/config_file_legacy.go#L9-L95>). Isso prova suporte implementado, não usuários ativos com arquivos antigos. Remover o formato depende de decisão de compatibilidade; testes antigos não a vetam. Não há inventário de instalações que permita afirmar inexistência desses arquivos.

modeToHeadless continua usado no [carregamento atual](<../../internal/config/config_load.go#L703>); não apagar junto com o arquivo por associação.

browser.provider é [rejeitado pela validação](<../../internal/config/validate.go#L112-L117>) e ainda [serializado por fidelidade](<../../internal/config/config_file_marshal.go#L187>). Conservar sua gravação não tem necessidade atual demonstrada. Retirar fidelidade de escrita é distinto de manter um diagnóstico útil para chave removida; não substituir rejeição por aceitação silenciosa.

## 7. MCP: aproveitar o SDK sem manter dois validadores

A versão declarada é [mcp-go v1.0.0](<../../go.mod#L10>). O [servidor atual](<../../internal/mcp/server.go#L16-L21>) não ativa validação nativa; o [mapa de handlers](<../../internal/mcp/handlers.go#L12-L21>) usa o validador próprio.

Correção importante: [argcheck.go](<../../internal/mcp/argcheck.go#L15-L68>) extrai propriedades dos schemas; não existe ali uma segunda lista manual independente de todos os tipos. A duplicação é do mecanismo de validação, não necessariamente da declaração dos tipos.

### 7.1. O que pode sair

Extração/cache de tipos, checagem genérica e wrappers podem sair se o SDK assumir o contrato escolhido. [typedArgsOf](<../../internal/mcp/argcheck.go#L31-L37>) só teve consumidor encontrado em teste: não precisa permanecer no binário para sustentar a suíte.

A [sugestão de nomes por distância de edição](<../../internal/mcp/argcheck.go#L104-L168>) é conveniência, não requisito de autorização. Pode ser retirada se erro claro com o campo inválido for suficiente. Não houve medição da recuperação de agentes para afirmar melhora ou piora.

### 7.2. Por que não basta ligar a opção

- O [helper de argumentos](<../../internal/mcp/handlers_helpers.go#L24-L61>) aceita valores numéricos/booleanos em strings; schema estrito pode rejeitá-los.
- O [schema de select](<../../internal/mcp/tools.go#L155-L162>) exige value, enquanto o [handler](<../../internal/mcp/handlers_interaction.go#L161-L181>) admite option como alias. Validar antes de normalizar pode rejeitar chamadas hoje aceitas. selector não está marcado como obrigatório nesse schema; nodeId é declarado e aceito, portanto não constitui divergência demonstrada.
- A documentação oficial de WithInputSchemaValidation diz que schemas que não compilam são ignorados. A opção não comprova validação de todas as ferramentas.
- WithStrictInputSchemaDefault não modifica RawInputSchema e respeita permissões explícitas de additionalProperties.
- [Testes que chamam handlerMap diretamente](<../../internal/mcp/handlers_test.go#L52-L67>) deixam de observar validação que passe ao servidor. Não manter wrapper de produção só para esses testes continuarem funcionando.

**Conclusão:** boa candidata sem nova dependência, após decidir quais coerções/aliases são necessários. Escolher uma validação responsável; duas camadas genéricas em paralelo não são simplificação.

O [caso de argumento malformado sem chamada upstream](<../../internal/mcp/argcheck_test.go#L49-L71>) tem resultado útil: não executar ação diferente por conversão silenciosa. Reorientá-lo à fronteira ativa é diferente de testar internamente o motor JSON Schema.

### 7.3. Aliases

[ref/element/target](<../../internal/mcp/tools_params.go#L28-L47>) e outros aliases são anunciados e [consumidos pelo handler](<../../internal/mcp/handlers_interaction.go#L133-L172>). Sua retirada é redução deliberada da API, não remoção transparente de código morto. Não há telemetria de clientes nesta análise.

Testes exclusivos dos aliases podem sair com o contrato removido. selector/query/nodeId/coordenadas não são todos sinônimos descartáveis; oferecem formas distintas de endereçamento. Não eliminar capacidade real sob o rótulo “alias”.

## 8. Sessões: SCS ainda não demonstrou ser menor

Os consumidores atuais incluem [login/revogação](<../../internal/dashboard/auth_api.go#L126-L154>), [middleware de sessão](<../../internal/handlers/middleware.go#L274-L299>) e [configuração de persistência/elevação](<../../internal/dashboard/session_config.go#L15-L29>).

O [Manager](<../../internal/browsersession/session.go#L191-L217>) diferencia Validate, que atualiza atividade, de Valid/IsElevated, que não devem prolongar a sessão durante revalidação. Também vincula validade à credencial e aplica elevação administrativa. São consumidores reais, não apenas testes históricos.

SCS oferece IDs, expiração, middleware e backends. **Não foi demonstrado que SCS mais armazenamento, integração de elevação e revalidação seja menor que a solução atual.** Conservar mapa, locks e snapshots por baixo de SCS pode resultar em duas infraestruturas.

A migração de sessões antigas não é necessariamente requisito: um logout único pode dispensá-la se for decisão de produto. Isso não autoriza desconectar usuários agora nem retirar persistência de reinícios futuros. O formato anterior não deve ser preservado só porque existe teste de round-trip.

Os [testes de debounce](<../../internal/browsersession/session_test.go#L177-L197>) e [de pontos de escrita](<../../internal/browsersession/session_test.go#L211-L257>) não tornam obrigatórios dois locks, quatro chamadas ou o hook beforeWrite. O resultado útil, quando necessário, é evitar perda/regressão de dados e não bloquear requisições por gravação, não congelar coordenação interna.

Sessões dos agentes têm [identidade, grants, navegador e ciclo próprio](<../../internal/session/store.go#L22-L84>); não entram automaticamente em SCS. Não há justificativa demonstrada para Redis, JWT ou serviço novo.

## 9. Persistência e políticas: consolidar sem criar outro subsistema

### 9.1. Escrita de snapshots

O [painel](<../../internal/browsersession/session.go#L435-L506>) e o [store dos agentes](<../../internal/session/store.go#L689-L741>) repetem mecanismos, mas têm diferenças de formato, elevação e tratamento de erro de rename. O helper possível é estreito, não um framework de armazenamento.

Sequência de snapshots pode impedir um estado antigo de sobrescrever o atual: isso é integridade de dados, não motivo para manter a implementação específica. Testes de coordenação que apenas contam chamadas ou exigem locks podem sair; a necessidade de não perder dados não desaparece com esses testes.

Não há fsync nos trechos observados. Arquivo temporário e rename não devem ser apresentados como prova de durabilidade contra falha de energia. Não somar economia desta região à economia de SCS, pois há sobreposição.

### 9.2. Grants e catálogo de rotas

O [catálogo](<../../internal/routes/routes.go#L70-L76>) não contém todos os metadados de grant/administração usados pelo [middleware](<../../internal/handlers/middleware_session_grants.go#L43-L72>). Há ainda [rotas administrativas e de sessão](<../../internal/handlers/middleware_session_grants.go#L118-L173>) fora da superfície de abas.

Portanto “derivar tudo do catálogo” foi uma simplificação excessiva. Capability global não é grant de sessão; GrantAll não concede administração automaticamente. Unificar apenas listas realmente repetidas pode ajudar; acrescentar outra tabela paralela agravaria o problema.

[sessionRequestAllowed](<../../internal/handlers/middleware_session_grants.go#L35-L38>) só teve consumidores de teste encontrados, enquanto [produção usa sessionRequestRefusal](<../../internal/handlers/middleware.go#L245>). O wrapper pode sair da produção; não é preciso apagar os resultados de autorização úteis para remover uma API criada para testes.

## 10. Candidatos menores: não há motivo novo para trocar bibliotecas

| Ponto | Avaliação crítica |
|---|---|
| [AttemptLimiter](<../../internal/authn/rate_limit.go#L45-L87>) | Registra falhas de login; limitador de todas as requisições muda a regra. Nenhum benefício líquido novo demonstrado. |
| [deepMerge](<../../internal/config/editor_patch.go#L39-L53>) | Helper pequeno. Biblioteca só para ele pode custar mais; JSON Merge Patch pode mudar null. Preservar campos não alterados tem valor, não o laço exato. |
| [always-on](<../../internal/strategy/alwayson/alwayson.go#L8-L17>) | Já chama autorestart. Não há segundo motor completo a apagar. |
| [TaskQueue](<../../internal/scheduler/queue.go#L3-L22>) | Já usa container/heap; equidade e limites por agente não são uma reinvenção do heap. |
| [chromedp, Cobra e SDK MCP](<../../go.mod#L5-L20>) | Já são reutilização de bibliotecas. Não há gargalo ou redução medida que sustente trocar a stack neste recorte. |

## 11. Impacto contabilizável e limites de certeza

- **399 linhas** nos dois arquivos de produção do pacote proxy eram superfície examinada, não 399 linhas removíveis. Políticas locais e adaptação continuam necessárias; ramos órfãos adicionais ficam fora dessa medida.
- **8 testes duplicados e 2 helpers** nas estratégias têm redundância demonstrada independentemente de nova biblioteca.
- Nos **26 testes do pacote**, a classificação recomenda excluir oito formas antigas, consolidar nove, reorientar cinco e manter quatro resultados. Isso inclui remoção deliberada de contratos sem consumidor encontrado, não apenas troca de motor.
- **6 testes adicionais e 3 helpers** estão associados ao registrador/lista e aos dois métodos de bridge sem uso encontrado. Sua exclusão acompanha confirmação e retirada desses ramos; não se soma como economia já realizada.
- Os demais subsistemas foram reavaliados por seus pontos relevantes e testes pontuais. **Não houve inventário completo de todos os testes de configuração, MCP, sessões e grants.** Não há número global honesto de testes removíveis nesses subsistemas.
- Contagem bruta não desconta adaptações e verificações substitutas. Não há estimativa de redução líquida, desempenho, custo ou prazo validada.

A conclusão mudou em relação à análise anterior: **limpeza orientada a consumidores reais tem evidência mais concreta que adotar Koanf/SCS por tamanho do código; ReverseProxy e validação do SDK continuam candidatas, mas não devem carregar contratos artificiais.**

## 12. Fontes e limites da verificação

Fontes primárias consultadas pelo navegador nesta revisão:

- [Código oficial de ReverseProxy](<https://go.dev/src/net/http/httputil/reverseproxy.go>): Rewrite, remoção de headers, limpeza de query, upgrade, cancelamento e erros de streaming. A página upstream não foi comparada byte a byte com o toolchain local declarado como Go 1.27.4.
- [mcp-go/server v1.0.0](<https://pkg.go.dev/github.com/mark3labs/mcp-go@v1.0.0/server>): opções de validação, schemas inválidos ignorados e limites de RawInputSchema. Não foi executado o SDK para comprovar os casos locais.
- [Koanf](<https://github.com/knadh/koanf>): composição, caminhos, decodificação e hooks. Nenhuma versão de adoção escolhida.
- [SCS](<https://github.com/alexedwards/scs>): sessões HTTP, timeouts, integração e armazenamento. Nenhum backend escolhido.
- [ISO/IEC/IEEE 29119-3:2021](<https://ieeexplore.ieee.org/document/9591577/>): consultados resumo e escopo públicos sobre documentação de testes. Não foi acessado o texto integral nem alegada conformidade. A norma não foi usada para declarar testes obrigatórios pela idade ou pelo nome.
- [AAIF Projects](<https://aaif.io/projects>): consulta de contexto; a extração não forneceu escopo de projetos suficiente para fundamentar a escolha do SDK. Não é atribuída aprovação da AAIF a nenhuma recomendação.

A [pesquisa comparativa anterior](<2026-12-05-analise-impacto-simplificacao.md#13-pesquisa-comparativa-complementar-proxy-httpwebsocket>) fornece o histórico das alternativas. Não foram executadas novas buscas gerais nesta revisão: foram abertas diretamente fontes conhecidas para esclarecer diferenças concretas.

Verificação local: leituras de código/testes e buscas pelo IntelliJ, revisão independente de testes e dos demais candidatos, inspeção dos chamadores e conferência documental. A ativação Serena não forneceu grafo utilizável nesta revisão; não houve substituição por shell externo. Buscas textuais não demonstram ausência de toda integração gerada ou externa. Não foram inspecionadas instalações de usuários, releases remotos nem telemetria de aliases/configurações antigas.

**O documento registra decisões analíticas e suas condições. Não autoriza execução, não promete equivalência ainda não testada e não preserva código apenas para deixar testes antigos aprovados.**
