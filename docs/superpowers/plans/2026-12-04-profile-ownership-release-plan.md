# Plano de implementação — propriedade de perfis e entrega do PinchTab

**Estado:** revisão 3, de 2026-12-05, alinhamento documental da execução da revisão 2 com a pesquisa técnica. Base de trabalho 5a0118d5, com alterações locais e candidato r22; versão local 0.15.8. A publicação aguarda aceite completo e CI do SHA final. Evidências: [checkpoint](<../../../.tools/profile-ownership-release/.tools/acceptance/release-status.md>).

**Objetivo:** entregar os recursos cobertos prontos para o agente usar, sem reparo prévio de código, configuração ou processos: o PinchTab prepara sessões válidas e mantém cache, cookies e ciclo de vida internamente. Preservar exclusividade e dados dos perfis; validar a aplicação real antes de publicar a nova versão do fork e conferir seus artefatos.

**Arquitetura:** manter os limites existentes entre Bridge, runtime de navegador e orquestrador. A política usa propriedade e estado de ciclo de vida explícitos; adaptadores pequenos cuidam das operações nativas. Descoberta de processos não substitui identidade do processo lançado.

**Execução:** seguir a skill executing-plans na retomada, preservando a autorização já estabelecida para o escopo aprovado. O pedido atual altera somente este documento; não retoma implementação, testes ou publicação. A sequência remanescente abaixo prevalece sobre itens históricos já executados. Caixas abertas nas etapas originais não ordenam repetir trabalho validado.

## 1. Escopo, restrições e destino

- Projeto: C:/utc/dev/pinchtab; base comparativa 4661f73562de4e8d263cf761dc6e2092f59f5c01; candidato anterior 5a0118d5b78b0412f9231e94432eb4fca05e4c09. Conferir estado atual antes da implementação. Esta revisão inclui cache, cookies e parada Windows; não inclui reparos genéricos de infraestrutura.
- Sem adicionar testes unitários. Sem executar testes unitários localmente. Preservar os testes existentes obrigatórios no CI; ajustar somente preparação e expectativas comprovadamente incompatíveis com os contratos aprovados. Não remover cobertura para obter aprovação.
- Aceite principal: executar o binário candidato neste computador, em portas e perfis sintéticos exclusivos, e observar as funcionalidades reais. Build, lint, inspeção e CI complementam essa validação, não a substituem. Quando o aceite usar MCP, antes da primeira operação registrar o endpoint e chamar `list_tabs`; correlacionar o `instanceId` observado com PID, executável, linha de comando, porta e `PINCHTAB_CONFIG` da candidata. Instância gerenciada pelo plugin ou sem essa correlação não valida o build e deixa o cenário `BLOCKED`; seguir `docs/guides/agent-functional-validation.md`.
- Preservar .idea/dictionaries e qualquer alteração alheia. Não modificar build/ ou node_modules/ como fonte da solução. Não alterar o navegador que atende esta conversa, perfis humanos nem o host DSH.
- Deploy deste plano: nova GitHub Release em omrehbein/pinchtab, contendo todos os artefatos definidos pela configuração do fork, seguida de instalação isolada do artefato publicado para verificação. Manter 0.15.8 como versão candidata e reconfirmar disponibilidade antes da tag. Nunca sobrescrever v0.15.7.
- Não acrescentar publicação Docker, Homebrew, npm registry ou ClawHub. Validar os pacotes existentes sem publicar em destinos não autorizados.
- Substituir o executável ativo dentro do DSH não está incluído: isso exigiria identificar a instalação-alvo e seu procedimento de atualização. Não confundir GitHub Release com atualização da instalação em uso.
- Reutilizar a autorização explícita de execução já estabelecida para commit, push, integração na main, nova tag e publicação nos alvos aprovados; conferir seu alcance antes de cada efeito externo. Esta revisão documental não executa esses efeitos nem concede autorização adicional.
- Não adicionar supervisor, framework de processos, serviço permanente de abas auxiliares, flags públicas de teste, dependências ou infraestrutura genérica de injeção de falhas. Preparar cenários isolados com os mecanismos existentes integra o aceite aprovado. Uma necessidade concreta que ultrapasse esses limites deve ser apresentada separadamente.

## 2. Contratos de domínio e SOLID

Invariantes:

1. Duas instâncias cooperantes nunca mantêm propriedade simultânea do mesmo diretório de dados. Diretório de dados e subperfil Chrome não são equivalentes.
2. Instância recusada não envia comandos, não fecha abas e não limpa dados da proprietária.
3. Somente o processo efetivamente lançado pela instância pode ser encerrado à força por ela. PID isolado e correspondência textual de caminho não constituem prova suficiente.
4. Navegador anexado pertence ao lançador externo: desconectar não equivale a encerrá-lo.
5. Saída confirmada, processo ativo e observação inconclusiva são resultados distintos. Resultado inconclusivo proíbe remoção e substituição destrutiva.
6. Fechar normalmente precede cancelamento destrutivo. Novo lançamento depende de confirmação de término do anterior.
7. Liberação da reserva, falha parcial e encerramento repetido não causam dupla espera, encerramento alheio ou perda de dados.
8. ProcessSingleton permanece autoridade nativa do Chromium. O lease do PinchTab coordena seus participantes, não lançadores externos nem máquinas distintas.
9. Prontidão é responsabilidade do produto: a primeira operação válida prepara os recursos necessários sem exigir aba auxiliar, reparo de sessão ou reinício manual pelo agente. Inicialização sob demanda é permitida; não é necessário manter tudo permanentemente ativo.
10. Recuperação interna respeita instância, dados autorizados e prazo da operação. Após efeito incerto, reconciliar antes de repetir. Falha não recuperável informa causa e estado, sem sucesso fictício nem manutenção manual como fluxo normal de uso.

DDD: usar vocabulário explícito de reserva de perfil, navegador próprio, navegador anexado, saída confirmada e inspeção inconclusiva. Manter regras no domínio atual de ciclo de vida; não criar camadas artificiais.

SOLID: responsabilidade única por reserva, descoberta e processo; adaptação por composição nos pontos de lançamento existentes; mesmo contrato observável nas plataformas; interfaces somente para operações realmente consumidas; política independente de gopsutil e chamadas nativas concretas. Não introduzir um framework de processos.

## 3. Sequência de execução

### Retomada da revisão 3 — executar somente o restante

**Trabalho preservado:** r22 concluiu F07 com timeout controlado do allocator, lançamento direto real, fechamento normal e persistência de cookie/localStorage após relançamento sob política de anexação ws/wss. A revisão estática do fechamento não encontrou pendências. As seis operações de cache/cookies antes e depois do fechamento da aba inicial passaram no cenário cold r22; build das seis plataformas e vet focalizado passaram. Manter essas evidências com seus hashes e configurações. A compilação cruzada não representa execução nativa. F09/F11/F18 e CI do SHA final permanecem pendentes; outras evidências anteriores continuam no checkpoint.

1. **Reconciliar o candidato.** Associar alterações locais, binário r22, configurações e resultados ao estado atual. Identificar exatamente quais evidências cada ajuste seguinte invalida. Resultado: lista remanescente sem reiniciar as etapas já concluídas.
2. **Corrigir somente a seleção de endpoint do cache.** Em [cache.go](<../../../internal/bridge/cache.go>), reproduzir POST /cache/clear com navegador próprio e AttachAllowSchemes=[ws,wss]. Hoje o caminho próprio monta http://127.0.0.1 pela porta e passa pela política de anexação. Rastrear onde Bridge/runtime conserva a identidade CDP da conexão ativa e reutilizar o endpoint exato dessa instância; se necessário, transportar esse valor pelo estado existente. Não duplicar descoberta, introduzir registro global ou remover a validação de anexação externa. Endpoint ausente deve produzir erro explícito, sem selecionar outro navegador. Resultado: cache próprio funciona com política externa restritiva e permanece vinculado à instância correta.
3. **Preservar as APIs apropriadas.** Manter Storage.clearCookies no executor de navegador e o alcance global aprovado. Manter a sessão interna oculta para Network.clearBrowserCache enquanto o protocolo fixado exigir sessão de alvo; preservar conexão criadora e seu encerramento em todos os caminhos. Nenhuma aba humana, aba auxiliar visível ou recurso permanente adicional. Resultado: limpar cache não apaga cookies/localStorage e não deixa alvo interno órfão, inclusive no cancelamento.
4. **Localizar a etapa do timeout do download.** Reutilizar a reprodução candidata e da v0.15.7, os dados de teste e os logs existentes. Em [download_fetch.go](<../../../internal/handlers/download_fetch.go>) e [cookie_types.go](<../../../internal/bridge/cookie_types.go>), distinguir obtenção de cookies/CDP, requisição HTTP, leitura e descompressão; conferir propagação do prazo e identificar a última etapa concluída, usando diagnósticos autorizados da IDE. Não executar chamadas que alterem dados humanos. Resultado: causa localizada e classificada antes de escolher a correção; a falha comum às duas versões é ponto de comparação, não diagnóstico nem dispensa do critério.
   - Se a causa for preparação incompatível do cenário, ajustar somente a preparação e manter as asserções do contrato.
   - Se a causa estiver na prontidão, sessão ou prazo já cobertos pelo plano, corrigir a camada responsável e revalidar os consumidores diretamente afetados.
   - Se a causa exigir alteração independente em download/descompressão, apresentar evidência, alteração mínima e autorização adicional necessária; não executar esse reparo nesta revisão.
5. **Concluir F09, F11 e F18 com recursos existentes.** Preparar dados, portas, processos e sessões exclusivamente sintéticos. Para F09/F11, localizar uma falha de inspeção/confirmação produzível de forma reversível e isolada; preservar ACLs globais, host DSH e processos alheios. Para F18, invalidar a sessão efetivamente consumida pela operação; invalidar somente a conexão nova do cache não comprova recuperação da sessão compartilhada. Registrar pré-condição atingida, ação, resultado e restauração. Se faltar mecanismo autorizado para uma pré-condição, registrar exatamente a capacidade ausente e manter apenas esse cenário pendente; não criar controles no produto por conveniência. Resultado: evidência real dos contratos já aprovados, sem ampliar a matriz.
6. **Revalidar impacto e concluir a entrega existente.** Executar os casos afetados pelo ajuste de cache, incluindo política ws/wss, anexação externa validada, ausência de aba inicial, preservação de dados e cancelamento. Aplicar os critérios F01–F18 e preservar evidências ainda válidas. Após a última alteração, fixar SHA e hashes, executar verificações existentes e CI obrigatório desse SHA, então seguir as etapas 7–8. Resultado: release e artefato isolado verificados, sem substituir a instalação DSH ativa.

**Limite da retomada:** não elevar prazos, ignorar testes, enfraquecer asserções ou modificar requisitos de publicação para obter aprovação. E2E local reprovado e CI remoto pendente são estados diferentes; registrar cada resultado no ambiente e SHA correspondentes.

### Etapas originais e contratos preservados

### Etapa 1 — Base e diagnóstico terminal

- [ ] Conferir branch, SHA, estado local, configuração MCP/IDE, versões de Go e ferramentas, navegador e instâncias já existentes.
- [ ] Inventariar os caminhos de lançamento normal, fallback direto, anexação CDP, parada, reinício, falha parcial e limpeza do orquestrador. Ler consumidores antes de alterar assinaturas.
- [ ] Obter os logs completos das falhas Go e E2E; comparar com o commit anterior para separar dívida preexistente de regressão. Não atribuir o E2E a uma hipótese sem a asserção concreta.
- [ ] Reutilizar a reprodução de cache na base, com 0/3 cenários aprovados; cookies não têm reprodução independente comprovada nessa base. Correlacionar alvo/sessão CDP, envio/resposta, detach e cancelamento antes e depois do fechamento da aba inicial. Sessão obsoleta é hipótese, não causa comprovada; não repetir diagnóstico concluído sem mudança relevante.
- [ ] Registrar contrato de listagem de abas: manter a listagem completa introduzida pelo ajuste anterior, com filtro explícito quando solicitado. Conferir propagação dessa regra entre Bridge e front door. Se o histórico autorizado exigir outro contrato, resolver essa divergência antes dessa alteração específica.
- [ ] Definir diretórios, portas, PID, executável e mecanismo de controle da instância candidata. Só usar canais expostos e autorizados; verificar antes que o navegador candidato possa ser observado sem trocar a instância do navegador desta conversa.

**Saída:** mapa de caminhos, falhas comprovadas, ambiente isolado e contratos suficientes para implementar. Sem execução de testes unitários.

### Etapa 2 — Propriedade do processo e fechamento correto

Arquivos iniciais: [bridge_lifecycle.go](<../../../internal/bridge/bridge_lifecycle.go>), [runtime/recovery.go](<../../../internal/bridge/runtime/recovery.go>), [cleanup.go](<../../../internal/bridge/cleanup.go>), [cleanup_windows.go](<../../../internal/bridge/cleanup_windows.go>) e seus consumidores diretos.

- [ ] Preservar, desde o lançamento, a referência nativa ao processo próprio e o resultado de sua espera. Reutilizar os recursos já oferecidos pelo Go e pelo runtime; confirmar sua semântica por plataforma antes de escolher uma API adicional.
- [ ] Separar solicitar fechamento, aguardar saída, desconectar CDP e encerrar à força. Evitar que um CancelFunc genérico esconda um kill antecipado.
- [x] Corrigir o fallback direto no proprietário do lançamento: r22 conserva wsURL exato, processo e waitDone; dentro de sync.Once, omite o fechamento se o processo já terminou, usa contexto independente limitado a 2s e conexão interrompida no cancelamento para Browser.close, aguarda até 2s pela saída e somente depois aplica a força existente e cancela os contextos. closeOwnedBrowser retorna para DirectFallback sem desconectar antes. Manter esse caminho separado da anexação externa; não redescobrir o navegador pela porta nem aplicar política de anexação ao fechamento próprio. Evidência funcional F07 e revisão estática registradas no checkpoint.
- [ ] Preservar a diferença entre navegador próprio e externamente anexado, mesmo quando ambos usam conexão remota internamente.
- [ ] Substituir sinalização por PID recém-enumerado como mecanismo de propriedade. No Linux, avaliar referência estável suportada pelo Go/pidfd; no Windows, manter handle do processo; no macOS, manter ciclo de espera do processo filho e nunca inferir identidade só por PID. Sem identidade segura, não forçar encerramento.
- [ ] Tratar erro de início e encerramento repetido sem vazamento, dupla espera ou bloqueio indefinido. Aplicar os prazos existentes; registrar timeout com estado final explícito.
- [ ] Corrigir a parada Windows em [cmd_server_background.go](<../../../cmd/pinchtab/cmd_server_background.go>) e [cmd_server_background_windows.go](<../../../cmd/pinchtab/cmd_server_background_windows.go>): identificar processos por mecanismo nativo, sem /proc ou ps; reutilizar shutdown autenticado para fechamento normal antes de Process.Kill. Confirmar a identidade da instância e a saída efetiva do servidor e navegador próprio; porta indisponível não comprova término. Manter o adaptador Windows separado da política de encerramento.

**Saída:** todos os caminhos próprios fecham normalmente primeiro e só encerram à força o processo cuja identidade permanece válida.

### Etapa 3 — Reserva, inspeção e manutenção conservadora

Arquivos iniciais: [profile_lease.go](<../../../internal/bridge/profile_lease.go>), [profile_lease_unix.go](<../../../internal/bridge/profile_lease_unix.go>), [profile_lease_windows.go](<../../../internal/bridge/profile_lease_windows.go>), [profile_process.go](<../../../internal/bridge/profile_process.go>), [profile_lock.go](<../../../internal/bridge/profile_lock.go>), [wait_for_exit.go](<../../../internal/bridge/wait_for_exit.go>).

- [ ] Manter lease exclusivo antes do lançamento, identidade estável do arquivo lateral e erro claro de duplicidade. Não remover esse arquivo ao liberar.
- [ ] Representar inspeção inconclusiva separadamente de ausência. Não converter erro relevante de leitura em lista vazia. Tratar processo desaparecido durante inspeção de modo distinto de acesso negado.
- [ ] Usar identidade canônica do diretório ao comparar aliases, caminhos absolutos, links e diferenças pertinentes à plataforma. Não confiar apenas em nome de executável e texto do argumento.
- [ ] Manter gopsutil como descoberta complementar, sem inventar garantia de completude que a biblioteca não oferece. Evitar que erro em processo comprovadamente alheio bloqueie a aplicação inteira.
- [ ] Não remover Singleton nativo só porque uma varredura local não encontrou processo. Delegar recuperação nativa ao Chromium; quando não houver evidência suficiente, retornar falha preservando o perfil.
- [ ] Rever ClearChromeSessions, MarkCleanExit, quarentena e exclusões de temporários: reserva isoladamente não autoriza alterar dados de navegador externo. Remover escrita prematura de estado de saída limpa; preservar a política configurada de restauração de abas.
- [ ] Manter estado de falha de encerramento observável. Não anunciar perfil disponível quando a saída ficou inconclusiva. Coordenar liberação final com o ciclo de vida sem prometer que um lock do processo sobreviva à sua morte.

**Saída:** nenhuma ação destrutiva usa ausência presumida como prova; limitação de diretórios externos/compartilhados fica explícita.

### Etapa 4 — Integração do servidor e orquestrador

Arquivos iniciais: [server/bridge.go](<../../../internal/server/bridge.go>), [orchestrator/instance_stop.go](<../../../internal/orchestrator/instance_stop.go>), [orchestrator/instance_launch.go](<../../../internal/orchestrator/instance_launch.go>), além dos consumidores localizados na etapa 1.

- [ ] Garantir configuração válida do perfil antes de servir requisições e preservar a recusa limpa de duplicidade.
- [ ] Fazer parada e reinício consumirem saída confirmada do proprietário, sem varredura global destrutiva de navegadores.
- [ ] Registrar estado desejado parado antes de Stop explícito; autorestart e always-on não recriam essa instância até Start explícito. Falha inesperada mantém a recuperação configurada. Reutilizar a estratégia existente e alinhar API, CLI e Dashboard, sem criar outro supervisor. Esta é uma decisão de comportamento da revisão, não uma causa já comprovada do reinício histórico.
- [ ] Coordenar exclusão de perfil temporário e metadados, preservando perfis persistentes e instâncias não pertencentes à operação.
- [ ] Conferir todos os chamadores de cleanup e hooks de shutdown; não reintroduzir encerramento amplo por conveniência.
- [ ] Corrigir a divergência comprovada de contrato de abas e o E2E diretamente relacionado, mantendo navegação, fechamento e roteamento por instância. Sem refatoração de abas fora desse alcance.

**Saída:** fluxo completo iniciar → operar → parar → reiniciar preserva uma instância por perfil e não interfere nas outras.

### Etapa 4A — Prontidão de cache e cookies

Arquivos iniciais: [bridge/cache.go](<../../../internal/bridge/cache.go>), [bridge/cookies.go](<../../../internal/bridge/cookies.go>), [handlers/cache.go](<../../../internal/handlers/cache.go>), [handlers/cookies.go](<../../../internal/handlers/cookies.go>), gestão existente de sessões/abas e consumidores API/CLI/MCP.

- [ ] Corrigir a causa demonstrada na etapa 1 e manter a preparação da sessão no Bridge/runtime. Cache não depende da sobrevivência de aba de usuário: obter sessão interna válida no ciclo de vida existente, sem navegação preparatória pelo agente nem abas visíveis de manutenção. Verificar quais comandos Network exigem sessão de alvo no protocolo utilizado; não presumir suporte no executor de browser.
- [ ] Preservar limpeza de cache HTTP em disco, sem apagar cookies, localStorage, IndexedDB ou CacheStorage. GET /cache/status informa capacidade, não conteúdo nem saúde. Retirar a dependência obrigatória de canClearBrowserCache, obsoleto; determinar suporte pelas capacidades verificadas do protocolo fixado, preservando canClear. Erro de transporte nunca vira true.
- [ ] Usar Storage.clearCookies na sessão de browser, com browserContextId quando houver contexto explícito, após verificar suporte no protocolo fixado. Quando o contexto for o padrão, omitir o identificador e manter a conexão da instância correta; nunca recorrer a outra instância. Preservar o alcance global existente de DELETE /cookies e do alias DELETE /tabs/{id}/cookies; explicitar nas descrições API/CLI/MCP que tabId não restringe a remoção à origem. Não criar API seletiva nesta revisão. A limpeza completa só pertence a tarefas que autorizem esse alcance.
- [ ] Vincular cancelamento e prazo à requisição sem cancelar o navegador compartilhado. Reutilizar prazos configurados, sem aumentá-los para esconder falhas. Recuperar sessão inválida antes do envio; após resultado incerto, reconciliar o efeito e não repetir exclusões às cegas. Não registrar valores de cookies.
- [ ] Atualizar somente documentação e descrições dos contratos afetados; remover preparação manual que passou a ser responsabilidade do produto. Não ensinar o agente a contornar defeitos conhecidos.

**Saída:** operações utilizáveis na primeira chamada válida e após fechamento da aba inicial, com alcance explícito e sem manutenção prévia pelo agente, conforme invariantes 9–10.

### Etapa 5 — Compatibilizar validação existente e preparar build

- [ ] Ajustar os quatro cenários antigos de cleanup para estabelecer propriedade realista do navegador simulado, sem adicionar testes unitários.
- [ ] Corrigir a expectativa antiga de remoção de lock após permission denied; manter preservação na dúvida.
- [ ] Atualizar o inventário existente de funções que excluem diretórios com o código efetivo.
- [ ] Preparar ProfileDir no cenário existente de shutdown e alinhar o teste de cleanup do orquestrador ao contrato de propriedade, sem enfraquecer o resultado esperado.
- [ ] Alinhar as expectativas existentes de abas ao contrato confirmado e corrigir defeitos reais apontados pelo E2E. Não usar skip, continue-on-error ou troca de expectativa sem justificativa.
- [ ] Executar formatação, build, vet e lint pelos comandos existentes via IDE, conferindo que não disparem testes unitários locais. Produzir binário candidato em diretório isolado, fora de build/ e node_modules/.
- [ ] Fixar SHA e SHA-256 do binário avaliado. Configuração e dados de teste devem ser reproduzíveis e sem credenciais humanas.

**Saída:** candidato executável e alterações de testes existentes justificadas, sem novo teste unitário.

### Etapa 6 — Aceite funcional local

Executar a matriz abaixo contra o binário real. Usar console da IDE para lançamento e diagnósticos permitidos, ferramentas de navegador autorizadas para navegação e controles, e APIs/CLI reais pelos canais permitidos. Não mudar o servidor PinchTab que atende esta conversa. Se faltar canal para observar a instância isolada, bloquear apenas o cenário dependente e reportar a capacidade faltante; não substituir por uma simulação e declarar aprovado.

Registrar por cenário: ID, objetivo, pré-condição, SHA/hash/versão, configuração, ação, resultado esperado, observado, logs limitados, horário, PIDs/portas, evidência e aprovado/reprovado/não executado. Executar antes do ajuste os cenários seguros que mostrem a falha; depois executar toda a matriz.

| ID | Pré-condição e ação real | Resultado obrigatório |
|---|---|---|
| F01 | Iniciar candidato com perfil sintético e abrir duas páginas locais. | Uma instância proprietária, navegação funcional e identificadores observáveis. |
| F02 | Com F01 ativa, iniciar segunda instância com mesmo diretório e outra porta. | Segunda instância recusada; PID, abas, URLs e estado funcional da primeira preservados. Não comparar arquivos voláteis que o próprio Chrome pode alterar. |
| F03 | Repetir F02 com alias de caminho suportado pela plataforma. | Mesma recusa; nenhuma segunda identidade de perfil. |
| F04 | Iniciar duas instâncias com diretórios distintos; parar uma. | Outra continua navegando e mantendo suas abas. |
| F05 | Conectar candidato a navegador externo exclusivamente criado para o cenário; desligar candidato. | Desconexão sem Browser.close, kill ou perda de abas do externo. |
| F06 | Usar perfil persistente sintético, gravar cookie e localStorage em origem local, fechar normalmente e reiniciar. | Processo anterior terminou; dados persistidos permanecem; restauração de abas respeita configuração. |
| F07 | Executar o lançamento direto de recuperação sob condição controlada e observável. | Browser.close e espera precedem força; dados persistentes preservados. Sem adicionar flag pública apenas para teste. |
| F08 | Interromper somente o processo PinchTab candidato, mantendo Chrome próprio vivo. Tentar nova instância. | Novo candidato não toma nem limpa o perfil; navegador sobrevivente preservado. Depois encerrar o navegador do cenário e verificar recuperação. |
| F09 | Produzir falha de inspeção em recurso exclusivamente sintético, com método reversível suportado. | Resultado inconclusivo explícito, nenhuma remoção e nenhum encerramento alheio. Não mexer em ACLs globais. |
| F10 | Simular falha de lançamento e repetir encerramento/recuperação em ambiente isolado. | Sem travamento, dupla espera ou reserva órfã depois da liberação segura. |
| F11 | Encerrar instância com perfil temporário; em segundo caso impedir confirmação de saída. | Exclusão só após confirmação; caso inconclusivo preserva diretório e informa falha. |
| F12 | Em duas instâncias, listar abas normais/about:blank, navegar e fechar pela entrada principal. | Contrato aprovado de listagem/filtro; roteamento correto; nenhuma operação na instância errada; última aba segue comportamento aprovado. |
| F13 | Reiniciar repetidamente instância com mesmo perfil; repetir cinco vezes F02/F04. | Nunca há substituição antes da saída anterior nem interferência entre perfis; nenhum processo candidato residual. |
| F14 | Em instância sintética recém-iniciada, solicitar status/limpeza de cache e limpeza de cookies sem navegação preparatória; repetir após fechar a aba inicial. | Chamadas concluem dentro do prazo, sem aba auxiliar solicitada ao agente, reparo de configuração ou reinício manual; registrar sessão usada e resposta. |
| F15 | Preparar cache HTTP em disco com origem local controlada, cookies e armazenamentos persistentes sintéticos; limpar cache duas vezes. | Recurso deixa de ser servido do cache em disco, com cache em memória controlado separadamente; cookies e demais armazenamentos permanecem. Status informa suporte sem converter falha de transporte em sucesso. |
| F16 | Preparar cookies em duas origens da instância A e na instância B; executar cada rota de limpeza em preparações separadas. | Ambas limpam globalmente o contexto de A conforme contrato anunciado; B permanece intacta. Descrições expostas ao agente não prometem exclusão por aba/origem. |
| F17 | No Windows isolado, parar servidor pela CLI; em execução separada, usar Stop da instância sob autorestart e always-on, depois Start. | Fechamento normal precede força, com saída efetiva comprovada e sem ps. Stop permanece parado além da janela configurada de recuperação; Start cria uma única instância. |
| F18 | Invalidar reversivelmente a sessão interna da instância sintética antes de uma operação; em caso separado cancelar requisição já enviada. | Produto recupera sessão antes do envio dentro do prazo. Caso incerto não repete efeito destrutivo nem cancela navegador compartilhado; retorna estado verificável, sem exigir reparo pelo agente. |

Não forçar reutilização de PID no sistema real. Sua garantia será demonstrada pelo mecanismo de referência estável e pela revisão de todos os caminhos de sinalização, complementadas pelos cenários de ciclo de vida. Não afirmar que F13 prova ausência de todas as corridas.

Cenário não executável neste Windows permanece explicitamente pendente até execução em ambiente compatível. Build multiplataforma não substitui validação comportamental de plataforma.

### Etapa 7 — CI obrigatório e publicação condicionada

Arquivos iniciais: [reusable-fork-release.yml](<../../../.github/workflows/reusable-fork-release.yml>), [release.yml](<../../../.github/workflows/release.yml>), workflows reutilizáveis existentes e [configuração GoReleaser do fork](<../../../.goreleaser.fork.yml>).

- [ ] Publicar os commits aprovados para validação remota, mantendo um SHA candidato explícito. Todos os testes existentes continuam obrigatórios no CI, incluindo Go e Windows, Dashboard, npm e plugin.
- [x] Conferir dependências existentes do fork: reusable-fork-release.yml já exige as seis suítes E2E (api, cli, infra, api-extended, cli-extended, infra-extended) e smoke. Preservar essa cadeia; não recriar jobs nem modificar o workflow para contornar falhas.
- [ ] Inspecionar continue-on-error, agregadores e outputs: falha real precisa chegar à condição final de publicação. Report de resumo não substitui status conclusivo do job.
- [ ] Validar cenários de ciclo de vida em runners Windows/Linux/macOS onde houver execução disponível. Reutilizar infraestrutura funcional/E2E; não adicionar testes unitários. Informar separadamente arquiteturas apenas compiladas e arquiteturas executadas.
- [ ] Corrigir falhas dentro do escopo, repetir verificações afetadas e o aceite final. Falha não relacionada que impeça publicação deve ser apresentada com evidência, nunca contornada.
- [ ] Conferir VERSION já ajustado para 0.15.8, manifestações autoritativas e scripts oficiais; reconfirmar compatibilidade e disponibilidade antes da publicação. Manter dependências fixadas.
- [ ] Reexecutar verificações do SHA final após qualquer mudança, inclusive versionamento. Fixar o mesmo SHA em todos os jobs, tag e build publicado; não usar main móvel como prova.
- [ ] Validar antes da tag: versão coerente, artefatos esperados, ausência da tag, checksums, nomes, conteúdo e smoke do empacotamento.
- [ ] Integrar na main conforme fluxo do repositório, validar o SHA resultante e disparar release oficial sem bypass. Publicar nova tag; jamais reusar v0.15.7.

**Saída:** todos os critérios aprovados para o SHA publicado. Verificações falhas, canceladas, pendentes ou inesperadamente ignoradas impedem deploy.

### Etapa 8 — Deploy completo do fork e pós-publicação

- [ ] Confirmar status terminal do workflow, release pública, tag/commit e inventário completo dos binários Windows/Linux/macOS e arquiteturas declaradas na configuração do fork.
- [ ] Baixar os artefatos pelo mecanismo autorizado da instalação/repositório. Conferir SHA-256 contra o arquivo de checksums e registrar proveniência; checksums isolados não equivalem a assinatura criptográfica do publicador.
- [ ] Extrair o artefato Windows publicado para diretório isolado, iniciar esse binário e confirmar versão, caminho e hash. Não validar apenas o build local anterior.
- [ ] Repetir F01, F02, F04, F06, F12, F14, F16 e F17 com o artefato publicado; confirmar encerramento e ausência de processos residuais do candidato.
- [ ] Verificar pacotes e manifesto de release; não alegar execução nativa das arquiteturas que só passaram por build.
- [ ] Entregar URLs do commit, CI, release, inventário de artefatos, hashes e relatório funcional. Preservar evidências sem segredos.

**Rollback:** antes de publicar, falha cancela a promoção. Após publicação, falha impede adoção local; encerrar somente a instância candidata após identificação, preservar os dados e voltar à instalação anterior explicitamente validada. Não presumir que v0.15.7 é uma base aprovada. Não reescrever tag ou substituir assets; corrigir em nova versão. Não restaurar cópia de perfil sobre navegador em execução.

## 4. Critérios finais de aprovação

- [ ] Nenhum teste unitário novo e nenhuma execução unitária local. Testes remotos existentes obrigatórios e aprovados.
- [ ] Aplicação real aprovada nos cenários pertinentes, com prova de preservação de navegador, abas e dados.
- [ ] Propriedade, identidade de processo e resultado inconclusivo preservados em todas as camadas.
- [ ] Revisão dos cinco princípios SOLID e das invariantes DDD sem abstração especulativa.
- [ ] Falhas originais explicadas e resolvidas; E2E não atribuído a hipótese sem logs.
- [ ] Nova release vinculada ao mesmo SHA validado, checksums conferidos e artefato publicado executado localmente.
- [ ] Instalação DSH ativa e dados humanos preservados. Nenhuma afirmação de atualização dessa instalação sem execução e autorização específicas.
- [ ] Prontidão comprovada por F14–F18, atendendo às invariantes 9–10 sem manutenção prévia pelo agente.

## 5. Referências e limites normativos

- [Playwright BrowserContext](<https://playwright.dev/docs/api/class-browsercontext#browser-context-clear-cookies>) e [implementação Chromium](<https://github.com/microsoft/playwright/blob/main/packages/playwright-core/src/server/chromium/crBrowser.ts>): cookies por contexto, independentes da sessão de aba; não autorizam mudar silenciosamente o alcance das rotas existentes.
- [Playwright cache](<https://github.com/microsoft/playwright/blob/main/packages/playwright-core/src/server/chromium/crNetworkManager.ts>) e [CDP Network](<https://chromedevtools.github.io/devtools-protocol/tot/Network/>): memória, disco e desativação de cache são operações distintas; canClearBrowserCache é obsoleto. Implementação concorrente não é norma universal.
- [Puppeteer browser management](<https://pptr.dev/guides/browser-management>), [Playwright close](<https://playwright.dev/docs/api/class-browser#browser-close>) e [Go Process.Kill](<https://pkg.go.dev/os#Process.Kill>): separar desconexão, fechamento normal, força e espera. No Windows, corrigir somente a descoberta por ps não corrige Kill prematuro.
- Limites: fontes concorrentes em main podem mudar. A pesquisa não comprovou a causa exata dos timeouts nem a estratégia efetiva do reinício histórico; hipóteses não dispensam a evidência exigida na etapa 1.

- [Pesquisa local e fontes técnicas](<../../../research/2026-12-04-browser-profile-ownership-report.md>): Chromium, Playwright, flock, LockFileEx, chromedp, pidfd e gopsutil.
- [ISO/IEC/IEEE 29119-3:2021](<https://ieeexplore.ieee.org/document/9591577/>): consultados resumo e escopo públicos. A norma trata documentação de testes, incluindo testes dinâmicos, funcionais e manuais. O texto integral não foi verificado; este plano não declara conformidade.
- [Playwright Test Agents](<https://playwright.dev/docs/test-agents>): referência oficial para plano em Markdown e distinção entre planejar, executar/gerar e reparar cenários. Não exige adotar Playwright, gerar testes unitários nem introduzir agentes extras neste projeto; a execução usa os canais autorizados existentes.

### Fontes verificadas na revisão 3

- [chromedp v0.16.0 Cancel](<https://pkg.go.dev/github.com/chromedp/chromedp@v0.16.0#Cancel>), [NewContext/Cancel](<https://raw.githubusercontent.com/chromedp/chromedp/v0.16.0/chromedp.go>) e [Browser.Execute](<https://raw.githubusercontent.com/chromedp/chromedp/v0.16.0/browser.go>): RemoteAllocator não recebe a condição de proprietário usada pelo fechamento normal; Browser.Execute rejeita Browser.close. Fundamentam o fechamento específico no proprietário do lançamento direto, sem troca de biblioteca.
- [CDP Target.createTarget](<https://chromedevtools.github.io/devtools-protocol/tot/Target/#method-createTarget>) e [Storage.clearCookies](<https://chromedevtools.github.io/devtools-protocol/tot/Storage/#method-clearCookies>): alvo oculto acompanha a sessão criadora; cookies podem ser limpos pelo endpoint do navegador. [Registro de handlers do Chromium](<https://chromium.googlesource.com/chromium/src/+/main/content/browser/devtools/browser_devtools_agent_host.cc>) distingue Storage de Network; conferir compatibilidade no protocolo fixado, pois main é uma referência móvel.
- [Puppeteer disconnect](<https://pptr.dev/api/puppeteer.browser.disconnect>) e [Microsoft TerminateProcess](<https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-terminateprocess>): desconectar preserva o navegador; encerramento forçado exige espera independente e não substitui fechamento normal.
- [Go context](<https://pkg.go.dev/context>) e [Google SRE — Effective Troubleshooting](<https://sre.google/sre-book/effective-troubleshooting/>): propagar prazos nas operações e testar hipóteses delimitadas antes de selecionar a correção do timeout.
- [Google Engineering Practices — Complexity](<https://google.github.io/eng-practices/review/reviewer/looking-for.html#complexity>): resolver a necessidade presente e evitar generalização especulativa. Referência de engenharia, não norma obrigatória do projeto.
- [GitHub Actions — needs](<https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#jobsjob_idneeds>): dependências malsucedidas impedem os jobs seguintes; preservar a cadeia de publicação existente.
