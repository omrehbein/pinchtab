# Análise de impacto de melhoria de simplificação do PinchTab

Data: 2026-12-05. Base: main, commit 7f00f249aa3ad62a505ced33b9a2adc6a06688d4, após pull.

> **Revisão posterior:** a [revisão crítica de código, testes e bibliotecas](<2026-12-05-revisao-critica-simplificacao.md>) corrige as conclusões deste documento. Ela identifica ramos sem consumidores de produção encontrados, classifica os testes do proxy e retira a presunção de ganho com Koanf/SCS. Preserve este texto como análise inicial e pesquisa comparativa; para as conclusões atuais, consulte a revisão vinculada.

## 1. Objetivo e limites

Identificar onde bibliotecas existentes, bibliotecas externas especializadas e recursos padrão podem substituir infraestrutura própria, reduzindo código e manutenção sem retirar capacidades deliberadamente.

Este documento é uma análise de impacto, não uma proposta fechada de arquitetura nem um plano de implementação. Não define etapas, cronograma, responsáveis ou aprovação para alterações. Nenhuma biblioteca foi instalada; nenhum código de produção foi alterado; não foram executados build ou testes.

A investigação concentrou-se em configuração, proxy, sessões, validação MCP e duplicações de política. Não constitui inventário exaustivo de código morto, auditoria de segurança ou comparação de todas as bibliotecas do mercado.

## 2. Conclusão executiva

- **Maior potencial bruto de redução: configuração.** Há 1.657 linhas numeradas nos dois arquivos de edição e outras 903 nos dois arquivos de representação/conversão JSON. Koanf pode assumir acesso por caminho e composição de configuração; não substitui sozinho validações, edição tipada nem fidelidade da serialização. Confiança média na redução líquida.
- **Melhor relação entre redução e certeza técnica: proxy HTTP/WebSocket.** A biblioteca padrão já fornece o transporte que hoje é parcialmente implementado à mão. A superfície examinada tem 399 linhas. As políticas de segurança e observabilidade permanecem. Confiança alta na sobreposição funcional, não na equivalência já validada.
- **Melhor reaproveitamento de dependência instalada: validação MCP.** mcp-go v1.0.0 oferece WithInputSchemaValidation e WithStrictInputSchemaDefault. O servidor atual não as habilita. Isso pode substituir parte das 252 linhas do validador próprio sem introduzir outra biblioteca; existem diferenças importantes de coerção e tratamento de schemas inválidos.
- **Impacto intermediário, migração mais sensível: sessões do painel.** SCS pode assumir infraestrutura genérica, mas autorização elevada, vínculo com a credencial e persistência precisam ser preservados. Não há evidência de que substitua todo o armazenamento das sessões dos agentes.

A maior superfície não é automaticamente o melhor investimento. Configuração exige mais adaptação; proxy tem substituição mais delimitada; MCP já possui um fornecedor instalado para a responsabilidade analisada.

## 3. Critérios e método de medição

O impacto foi classificado por volume de código próprio candidato, quantidade de responsabilidades genéricas transferíveis, manutenção recorrente evitada, código adaptador remanescente e risco de mudança de comportamento.

Os números abaixo são **linhas numeradas retornadas pela leitura estruturada integral**, incluindo comentários, linhas vazias e eventual linha final vazia. Não são linhas executáveis, estimativas de economia ou promessas de exclusão integral. A cobertura foi contínua de L1 até a última linha indicada.

| Superfície examinada | Linhas observadas | Interpretação |
|---|---:|---|
| [editor_get.go](<../../internal/config/editor_get.go>) + [editor_set.go](<../../internal/config/editor_set.go>) | 727 + 930 = **1.657** | Acesso e conversão por campo, incluindo regras próprias que ficam. |
| [config_file_json.go](<../../internal/config/config_file_json.go>) + [config_file_marshal.go](<../../internal/config/config_file_marshal.go>) | 257 + 646 = **903** | Tipos de representação e conversões; não totalmente substituíveis por Koanf. |
| [proxy.go](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go>) + [proxy_ws.go](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy_ws.go>) | 254 + 145 = **399** | Transporte misturado com políticas e observabilidade. |
| [Sessões do painel](<../../internal/browsersession/session.go>) | **520** | Infraestrutura de sessão misturada com regras administrativas. |
| [Sessões dos agentes](<../../internal/session/store.go>) | **763** | Identidade, grants, revogação, eventos e persistência; não somar como economia de SCS. |
| [argcheck.go](<../../internal/mcp/argcheck.go>) | **252** | Validação genérica, coerção e sugestões de parâmetros. |
| [middleware_session_grants.go](<../../internal/handlers/middleware_session_grants.go>) | **384** | Políticas próprias; biblioteca não elimina a necessidade da política. |
| [config_file_legacy.go](<../../internal/config/config_file_legacy.go>) | **110** | Compatibilidade e helper compartilhável; não é integralmente código descartável. |

Não foi calculada redução líquida: faltam os adaptadores equivalentes. A economia real seria código próprio retirado menos código próprio acrescentado. Código transferido para dependências continua existindo e continua exigindo manutenção de versões.

## 4. Configuração: maior potencial de volume, substituição parcial

### Evidência atual

[GetConfigValue](<../../internal/config/editor_get.go#L16-L48>) e [SetConfigValue](<../../internal/config/editor_set.go#L16-L78>) delegam para numerosos acessores por seção e campo. Exemplos incluem getServerField/setServerField, getBrowserField/setBrowserField e getTabPolicyField/setTabPolicyField.

O [catálogo configSections](<../../internal/config/editor_sections.go#L8-L34>) já centraliza seções; seria incorreto afirmar que não existe centralização. A repetição restante está principalmente na enumeração e conversão dos campos. O [mapa securityBoolFields](<../../internal/config/editor_set.go#L507-L520>) também já reduz parte da duplicação.

[FileConfig.MarshalJSON](<../../internal/config/config_file_marshal.go#L169-L200>) constrói manualmente representações de campos. [FileConfigFromRuntime](<../../internal/config/config_file_marshal.go#L385-L408>) faz uma conversão diferente, de configuração efetiva para configuração persistível. As duas responsabilidades não devem ser confundidas.

### Biblioteca candidata e cobertura verificada

**github.com/knadh/koanf/v2.** A documentação oferece caminhos delimitados, Get, Set, composição de fontes, merge e UnmarshalWithConf. Providers e parsers têm módulos separados; não é necessário introduzir integrações remotas.

Koanf não está entre as dependências diretas examinadas. Exigiria dependência nova e escolha posterior de versão. Não houve verificação de licença, vulnerabilidades ou compatibilidade de uma versão fixada.

### O que poderia deixar de existir

- Ramos repetitivos que apenas localizam um campo básico, leem seu valor e o devolvem.
- Parte da atribuição repetitiva por caminhos conhecidos, após interpretação tipada do valor.
- Mecânica própria de composição de mapas e caminhos, quando o comportamento de merge coincidir.
- Representações JSON realmente redundantes, mediante uso dos tipos adequados com encoding/json; este último ganho é de consolidação do modelo, não uma entrega automática de Koanf.

### O que não seria eliminado

- Rejeição de chaves desconhecidas e limitação dos campos editáveis.
- Conversão das strings da interface de linha de comando para os tipos corretos.
- [Validação de allowedDomains](<../../internal/config/editor_set.go#L529-L535>), tratamento de segredos e políticas de segurança.
- Diferença entre ausente, null, false, zero e listas vazias; convenções CSV e JSON já aceitas.
- Regras de aliases, precedência, aplicação em execução, persistência segura e conversão de duração.
- Fidelidade de leitura/gravação: o [campo provider removido](<../../internal/config/config_file_marshal.go#L186-L199>) ainda é preservado explicitamente na representação.

**Impacto:** potencial alto, confiança média. A superfície de 2.560 linhas contextualiza o custo atual, mas não significa que uma biblioteca apague 2.560 linhas. Se Koanf for colocado por baixo dos mesmos switches, não haverá simplificação relevante.

## 5. Proxy: substituição mais direta por biblioteca padrão

### Evidência atual

[ProxyWebSocket](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy_ws.go#L21-L102>) implementa dial TCP/TLS, hijack, handshake e cópia bidirecional. [Forward](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L54-L175>) cria a requisição de saída, encaminha a resposta e implementa streaming com buffer e flush.

Há consumidor direto em [orchestrator/proxy.go](<../../internal/orchestrator/proxy.go#L235>), além do encaminhamento pelo próprio pacote. Portanto, não basta trocar um único chamador.

### Substituto e eliminação candidata

**net/http/httputil.ReverseProxy**, da biblioteca padrão. A documentação e o código oficial verificam Rewrite, Transport, ModifyResponse, ErrorHandler e tratamento de upgrade com transporte bidirecional e cancelamento.

Poderiam sair do código próprio:

- Dial e handshake WebSocket manuais.
- Coordenação manual das cópias entre conexões e parte do encerramento.
- Laço de streaming HTTP e tratamento mecânico dos cabeçalhos de transporte.
- Separação manual HTTP/WebSocket onde o ReverseProxy assumir ambos.

### O que precisa permanecer

A [validação após rewrite](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L64-L90>), filtragem de credenciais, política de cabeçalhos, propagação de identidade, tradução de erros e métricas são regras do PinchTab.

O [callback OnResponse para JSON pequeno](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L140-L157>) e o enriquecimento de atividade precisam de adaptação; não desaparecem por usar ReverseProxy. Comportamento de redirects, cookies, timeouts, cancelamento, streaming e esquemas ws/wss exige comparação com os chamadores atuais.

**Impacto:** alto em manutenção de protocolo; superfície de 399 linhas, remoção parcial. **Custo adicional de dependência externa: nenhum.** É o candidato com melhor sustentação para retirar infraestrutura própria sem mudar o propósito do produto.

## 6. Validação MCP: usar primeiro o SDK já instalado

### Evidência atual

O [go.mod](<../../go.mod#L10>) declara mcp-go v1.0.0. [NewServer](<../../internal/mcp/server.go#L13-L31>) habilita capacidades e recuperação, mas não configura validação de schema. [handlerMap](<../../internal/mcp/handlers.go#L19>) aplica o wrapper próprio withTypedArgChecks.

[argcheck.go](<../../internal/mcp/argcheck.go#L15-L89>) extrai propriedades do schema para rejeitar argumentos desconhecidos. O mesmo arquivo implementa validateTypedArgs, typedArgIsReadable e mensagens de ajuda. Já reutiliza os schemas das ferramentas: não mantém uma segunda lista manual de tipos.

### Recurso verificado na versão v1.0.0

A documentação versionada do SDK expõe:

- WithInputSchemaValidation: valida argumentos contra o inputSchema e retorna erro de execução da ferramenta quando inválidos.
- WithStrictInputSchemaDefault: define additionalProperties:false para schemas estruturados sem configuração explícita dessa propriedade.

### O que poderia ser eliminado

- Extração e cache próprios de propriedades, na parte usada exclusivamente pela validação.
- validateDeclaredArgs e sua enumeração de argumentos, caso o contrato equivalente seja assumido pelo SDK.
- validateTypedArgs e typedArgIsReadable, na parte substituída por schema após resolver coerções.
- O wrapper withTypedArgChecks, se não restar responsabilidade adicional nele.

### Limites relevantes

O SDK valida estritamente; o [código atual](<../../internal/mcp/argcheck.go#L174-L229>) aceita algumas representações convertíveis. Rejeitá-las passa a ser mudança de comportamento, não mera eliminação interna.

A documentação informa que schemas que não compilam são silenciosamente ignorados pela validação do SDK. Também informa que RawInputSchema não é modificado pela opção de strict default. Logo, ativar duas opções não comprova equivalência nem validação de todas as ferramentas.

Sugestões de nomes próximos, formatação dos erros e convenções de aliases não são automaticamente preservadas. O [validador atual](<../../internal/mcp/argcheck.go#L104-L168>) inclui ajuda ao agente que não deve ser contabilizada como validação genérica descartável sem uma decisão explícita.

**Impacto:** médio em volume, alto em reaproveitamento; superfície de 252 linhas. **Nenhuma dependência direta nova é necessária para avaliar o recurso do SDK.** Usar jsonschema/v6 diretamente é uma alternativa secundária, não a primeira escolha, pois pode duplicar integração já fornecida pelo SDK.

Esta constatação refina a discussão anterior, que considerava apenas integrar uma biblioteca JSON Schema diretamente.

## 7. Sessões do painel: biblioteca útil, contrato próprio significativo

### Evidência atual e candidato

O [Manager do painel](<../../internal/browsersession/session.go#L35-L102>) combina tokens, tempos de sessão, elevação, locks e armazenamento. O candidato **github.com/alexedwards/scs/v2** oferece carregamento/gravação por middleware, expiração por inatividade e absoluta, regeneração de token e integração com armazenamentos no servidor.

Poderiam sair implementações próprias de geração e gerenciamento genérico do identificador, expiração, manutenção periódica e armazenamento de sessão, **na medida em que o backend escolhido efetivamente forneça o comportamento correspondente**.

### O que permanece e reduz o ganho líquido

- [Elevação administrativa](<../../internal/browsersession/session.go#L205-L218>), janela de privilégio e sua persistência configurável.
- Vínculo da sessão à credencial do servidor e invalidação decorrente de sua alteração.
- Leituras de autenticação sem atualização de atividade, configuração dinâmica e integração com endpoints que usam sessões.
- Migração dos dados persistidos, caso se deseje preservar sessões existentes.

SCS não preserva automaticamente o arquivo JSON atual. Um armazenamento em memória perde sessões após reinício; um backend persistente acrescenta seu próprio custo; um adaptador que mantenha toda a persistência caseira pode consumir boa parte da economia.

As [sessões dos agentes](<../../internal/session/store.go#L22-L84>) têm grants, identidade, navegador e hooks de ciclo de vida. Não são equivalentes às sessões HTTP do painel. As 763 linhas desse arquivo não entram como código eliminável por SCS.

**Impacto:** intermediário, confiança média na parte genérica e baixa na redução líquida sem escolha de armazenamento. Superfície do painel: 520 linhas. Não há justificativa comprovada para introduzir Redis, serviço externo ou JWT apenas para simplificar este componente.

## 8. Persistência compartilhada: oportunidade real, mas diferente de adotar biblioteca

[snapshotTouchLocked/snapshotLocked/writeSnapshot](<../../internal/browsersession/session.go#L435-L504>) e [snapshotLocked/maybeSnapshotTouchLocked/writeSnapshot](<../../internal/session/store.go#L689-L741>) repetem o padrão de snapshot, sequência de gravação e arquivo temporário.

As regiões somam 123 linhas numeradas, incluindo declarações, comentários e espaços. É uma medida da região comparada, não um total removível: os formatos e contratos não são idênticos.

Uma abstração interna de persistência poderia reduzir duplicação. Uma biblioteca transacional pode assumir outras garantias, mas não foi demonstrada uma substituição menor e equivalente nesta investigação. Adicionar um banco apenas por essas duas regiões não tem ganho líquido estabelecido.

Esse ganho não deve ser somado ao ganho de substituir sessões por SCS: são propostas sobre parte da mesma superfície.

## 9. Eliminações que não dependem de bibliotecas

| Candidato | Evidência e eliminação possível | Restrição |
|---|---|---|
| Configuração antiga | [legacyFileConfig, convertLegacyConfig e isLegacyConfig](<../../internal/config/config_file_legacy.go#L9-L95>) podem deixar de integrar o carregamento normal. | Requer encerramento de compatibilidade e tratamento dos arquivos existentes. modeToHeadless está no mesmo arquivo e não foi provado descartável. |
| Aliases depreciados | [selectorAliasParams e aliases ref/element/target](<../../internal/mcp/tools_params.go#L28-L47>) podem sair junto com caminhos de resolução equivalentes. | Consumidores antigos quebram; não é substituição transparente. |
| Listas paralelas de grants | [Classificação por método/caminho](<../../internal/handlers/middleware_session_grants.go#L181-L378>) pode ser derivada do [catálogo de rotas](<../../internal/routes/routes.go#L70>). | Manter distinção entre capability, grant, propriedade e administração. Nenhuma biblioteca apaga a necessidade dessas regras. |

A arquitetura futura de clientes e perfis não é pré-requisito para analisar essas duplicações. Esta análise não propõe sua implementação nem trata autorização como código dispensável.

## 10. Onde não há evidência de ganho por nova biblioteca

- [AttemptLimiter](<../../internal/authn/rate_limit.go#L45-L87>): conta falhas de login em janela, não todas as requisições. Um limitador genérico pode mudar a proteção.
- [deepMerge](<../../internal/config/editor_patch.go#L39-L53>): helper pequeno. Uma biblioteca só para ele tem benefício fraco; JSON Merge Patch também pode alterar a semântica de null.
- [always-on](<../../internal/strategy/alwayson/alwayson.go#L8-L17>): já reutiliza autorestart, portanto não existe um segundo motor inteiro a eliminar ali.
- [TaskQueue](<../../internal/scheduler/queue.go#L9-L22>): já usa container/heap; distribuição e limites por agente são regras próprias.
- Troca de chromedp, Cobra ou mcp-go: já são bibliotecas usadas pelo projeto, conforme [go.mod](<../../go.mod#L5-L20>). Não foi demonstrado que outra stack retiraria mais código do que exigiria de adaptação.

## 11. Comparação final de impacto

| Candidato | Potencial de reduzir código próprio | Dependência adicional | Confiança no encaixe | Principal custo remanescente |
|---|---|---|---|---|
| Configuração / Koanf | Maior superfície bruta; redução líquida não medida | Sim | Média | Edição tipada, validação, fidelidade de JSON e integração. |
| Proxy / ReverseProxy | Alto para transporte e manutenção de protocolo | Não, biblioteca padrão | Alta na capacidade | Políticas de segurança, callbacks e contrato HTTP. |
| MCP / validação do mcp-go | Médio em linhas, alto em aproveitar o que já existe | Não, SDK já instalado | Alta na existência do recurso; média na equivalência | Coerções, schemas inválidos e qualidade dos erros. |
| Painel / SCS | Intermediário e condicionado ao armazenamento | Sim | Média | Elevação, invalidação, persistência e dados existentes. |
| Persistência compartilhada | Localizado; não somar ao ganho de SCS | Não necessariamente | Média | Contratos e formatos distintos. |

**Conclusão:** configuração é a maior área candidata por volume; ReverseProxy é a substituição mais direta; a validação nativa de mcp-go é a oportunidade mais clara sem nova dependência. Não há base para afirmar que uma única biblioteca eliminaria todos esses subsistemas ou que a soma das superfícies corresponde a economia real.

## 12. Fontes e grau de verificação

Fontes consultadas pelo navegador autorizado em 2026-12-05:

- [Koanf — documentação do projeto](https://github.com/knadh/koanf): providers, parsers, caminhos, composição e separação de módulos.
- [Koanf — API](https://pkg.go.dev/github.com/knadh/koanf/v2): Set e UnmarshalWithConf; não houve fixação de versão para adoção.
- [ReverseProxy — biblioteca padrão](https://pkg.go.dev/net/http/httputil#ReverseProxy): pontos de extensão.
- [Implementação oficial de ReverseProxy](https://go.dev/src/net/http/httputil/reverseproxy.go): handleUpgradeResponse, cópia bidirecional e cancelamento. Fonte upstream consultada; não foi comparada byte a byte com o toolchain local.
- [mcp-go/server v1.0.0](https://pkg.go.dev/github.com/mark3labs/mcp-go/server@v1.0.0): opções de validação, limites de schemas inválidos e RawInputSchema; corresponde à versão declarada no projeto.
- [SCS](https://github.com/alexedwards/scs): sessões HTTP, timeouts e backends; nenhuma versão foi selecionada para instalação.
- [JSON Schema para Go](https://github.com/santhosh-tekuri/jsonschema): alternativa secundária; dependência indireta já declarada no projeto.
- [AAIF Projects](https://aaif.io/projects): consulta de contexto do ecossistema. A extração disponível não trouxe descrição suficiente dos projetos para fundamentar escolha de SDK; nenhuma aprovação ou recomendação da AAIF é atribuída às bibliotecas citadas.

A análise não inclui benchmark, prova de migração, inventário completo de consumidores externos, avaliação de licenças, verificação de vulnerabilidades das dependências ou demonstração executável de equivalência. Os candidatos indicam onde código pode ser substituído, não autorização para removê-lo.

## 13. Pesquisa comparativa complementar: proxy HTTP/WebSocket

Pesquisa realizada em 2026-12-05, antes de planejamento e implementação. Objetivo: confrontar a recomendação de ReverseProxy com alternativas e verificar se outra opção simplificaria mais o caso atual do PinchTab.

### 13.1. Método e cobertura

A descoberta utilizou Google, seguida de leitura das fontes primárias pelo PinchTab. Consultas utilizadas:

- Go reverse proxy httputil ReverseProxy alternatives websocket streaming goproxy fasthttp
- Go reverse proxy alternatives vulcand oxy elazarl goproxy Caddy websocket

Foram comparados transporte HTTP/WebSocket, integração com net/http, streaming, pontos de extensão, dependências e custo de adaptação. As capacidades documentadas foram confrontadas com os dois arquivos do pacote proxy e com sua integração no orchestrator. Resultados de busca e benchmarks publicados não foram tratados como prova de desempenho do PinchTab.

### 13.2. Alternativas e adequação

| Alternativa e fonte primária | Capacidade verificada | Avaliação para o PinchTab |
|---|---|---|
| [httputil.ReverseProxy](https://pkg.go.dev/net/http/httputil#ReverseProxy) | Transporte HTTP, upgrade WebSocket, streaming, Rewrite, Transport, ModifyResponse e ErrorHandler. | Melhor encaixe entre as opções examinadas: mantém net/http e não adiciona dependência externa. |
| [Oxy v2 / forward](https://pkg.go.dev/github.com/vulcand/oxy/v2/forward) | forward.New retorna um *httputil.ReverseProxy pré-configurado. O [projeto Oxy](https://github.com/vulcand/oxy) também oferece balanceamento, limites e circuit breaker. | Para a necessidade atual de transporte, acrescenta uma camada sobre a mesma implementação. Os componentes adicionais não têm necessidade demonstrada neste recorte. |
| [fasthttp-reverse-proxy](https://github.com/yeqown/fasthttp-reverse-proxy) | Proxy HTTP/WebSocket baseado em fasthttp. | Exige adaptação da integração atual com net/http. O próprio [fasthttp](https://github.com/valyala/fasthttp) recomenda net/http para a maioria dos casos e posiciona sua alternativa para cargas específicas de alto desempenho. Não há gargalo medido no PinchTab que justifique essa troca. |
| [goproxy](https://github.com/elazarl/goproxy) | Proxy HTTP/HTTPS programável; documentação orienta configurar o cliente para usá-lo como proxy de navegação. | Seu foco é diferente do encaminhamento interno às instâncias. Não foi demonstrada vantagem de simplificação para esse contrato, sem afirmar impossibilidade técnica de adaptação. |
| [Caddy / reverse_proxy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy) | Proxy completo com WebSocket, balanceamento, controles de streaming e de fechamento de conexões em recarga. | É adequado como infraestrutura de entrada, mas introduziria configuração e integração adicionais neste uso interno. Não elimina callbacks, autenticação e observabilidade próprios do PinchTab. |
| [coder/websocket](https://github.com/coder/websocket) | API para aceitar, abrir e manipular conexões WebSocket, com contexto e controle de fechamento. | Tem melhor justificativa quando a aplicação precisa interpretar ou alterar mensagens. Não substitui o proxy HTTP e ainda exige coordenação do encaminhamento entre conexões. |

A comparação não demonstra que ReverseProxy seja superior em todo cenário. Oxy passa a ser mais relevante quando seus middlewares adicionais são necessários; Caddy quando a necessidade é operar um proxy completo; uma biblioteca WebSocket quando é preciso trabalhar com mensagens em vez de apenas transportar bytes. Nenhuma dessas necessidades foi estabelecida para a simplificação analisada.

### 13.3. Código próprio que a pesquisa sustenta como substituível

A [implementação oficial do Go](https://go.dev/src/net/http/httputil/reverseproxy.go) contém handleUpgradeResponse, transporte bidirecional e cancelamento. Isso corresponde às responsabilidades mantidas em [ProxyWebSocket](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy_ws.go#L21-L102>) e no [laço de streaming HTTP](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L160-L174>).

São candidatos à remoção após substituição equivalente:

- Conexão e handshake WebSocket manuais.
- Coordenação das goroutines de cópia e parte do encerramento das conexões.
- Laço manual de leitura, escrita e flush HTTP.
- Parte do tratamento mecânico dos cabeçalhos de transporte.

A biblioteca não conhece os recursos, credenciais e políticas do PinchTab. Validação de destino, filtragem específica, identidade da requisição, tradução de erros e observabilidade permanecem responsabilidades locais. A superfície de 399 linhas não equivale a 399 linhas elimináveis.

### 13.4. Diferenças concretas que impedem substituição automática

| Aspecto | Evidência atual e comportamento da alternativa | Consequência para a avaliação |
|---|---|---|
| Timeout total | O [DefaultClient](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L18-L28>) usa http.Client.Timeout. A [documentação de Client](https://pkg.go.dev/net/http#Client) informa que esse prazo inclui conexão, redirects e leitura do corpo. ReverseProxy recebe um RoundTripper, não um http.Client. | Reaproveitar apenas Client.Transport não transfere o timeout total. Preservar essa regra exige adaptação explícita; não é suficiente copiar o transporte. |
| Redirecionamentos | O [caminho atual](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L133-L138>) chama Client.Do. O [contrato de RoundTripper](https://pkg.go.dev/net/http#RoundTripper) não inclui seguir redirects, e o transporte padrão não o faz por conta própria. | A substituição direta pode passar respostas 3xx ao cliente onde antes havia seguimento interno. A documentação não demonstra se todos os destinos atuais produzem esses redirects. |
| Cabeçalhos e credenciais | O [filtro atual](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L31-L51>) trata cookies e identidade. A [integração no orchestrator](<../../internal/orchestrator/proxy.go#L124-L160>) injeta credenciais e dados da instância. | A limpeza padrão de cabeçalhos de transporte não substitui essas políticas. Rewrite fornece um ponto de integração, não autorização de recursos. |
| Streaming | O código atual realiza flush após cada bloco. ReverseProxy oferece FlushInterval e flush imediato para respostas reconhecidas como streaming e corpos de tamanho desconhecido. | O padrão da biblioteca não equivale a flush após cada escrita para todas as respostas. O contrato de latência e streaming não pode ser presumido a partir do simples uso da biblioteca. |
| Observabilidade e corpo JSON | O [callback OnResponse](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go#L140-L157>) inspeciona respostas JSON pequenas; outros callbacks enriquecem atividade. | ModifyResponse é um ponto de adaptação, mas preservar inspeção, entrega do corpo e ordem dos efeitos requer código próprio. |
| Encerramento WebSocket | A [documentação de Server.Shutdown](https://pkg.go.dev/net/http#Server.Shutdown) afirma que não fecha nem espera conexões retiradas do controle HTTP, como WebSockets. | O cancelamento dentro do proxy não equivale ao encerramento global de todas as conexões. O ciclo de vida da aplicação continua relevante. |
| URL e query | A [documentação de ReverseProxy](https://pkg.go.dev/net/http/httputil#ReverseProxy) descreve limpeza de parâmetros inválidos antes de Rewrite e remoção de cabeçalhos Forwarded. | Preservação literal de URL/query não é automática. O comportamento precisa ser confrontado com os contratos atuais; não se deve copiar dados cegamente para simular equivalência. |

Esses pontos são diferenças e limites comprovados por código e documentação, não falhas reproduzidas em uma implementação migrada.

### 13.5. Conclusão da pesquisa

**ReverseProxy permanece a alternativa mais adequada entre as examinadas para simplificar o transporte interno do PinchTab.** A conclusão se apoia na sobreposição funcional, integração com net/http e ausência de dependência externa adicional, não em popularidade ou promessa de desempenho.

A pesquisa valida a escolha como candidata, mas não comprova equivalência da migração. Não foi encontrada alternativa que demonstrasse menor complexidade total para os requisitos atuais. Isso não equivale a uma busca exaustiva de todas as bibliotecas existentes.

Não foram executados implementação, benchmark ou testes funcionais. Não foram fixadas versões para adoção das alternativas externas, nem concluídas avaliações de licença, vulnerabilidades e manutenção de cada projeto. As páginas oficiais foram consultadas na data da pesquisa e podem evoluir; não houve comparação byte a byte com o código da biblioteca padrão no toolchain local. Nenhuma mudança de arquitetura, instalação ou remoção de código está autorizada por esta conclusão.
