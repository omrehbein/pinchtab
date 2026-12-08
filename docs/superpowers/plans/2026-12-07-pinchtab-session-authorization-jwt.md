# Plano de implementação — autorização de abas PinchTab com credencial opaca

## Decisão validada

Manter a credencial opaca CSPRNG existente. Não adicionar JWT nem biblioteca JOSE. O PinchTab consulta estado autoritativo somente para autenticação, revogação manual e ownership de abas. JWT não elimina lookup e acrescenta claims, chave privada, rotação, parser e riscos sem existir verificador independente. `github.com/golang-jwt/jwt/v5` só deve ser reavaliado se surgir exigência comprovada de validação offline por outro serviço.

## Objetivo

Autorizar cada identidade `(profileId, sessionId)` a controlar somente suas abas. `profileId` identifica um perfil PinchTab estável e `sessionId` identifica a instância lógica do agente ou chat dentro dele. `sessionId` participa da autenticação e do ownership. `installationId` não participa da autenticação, do ownership, da migração nem de fallback.

## Contratos obrigatórios

### Perfil e principal autenticado

- Criar `profileId` imutável no formato `prof_<UUIDv4>` e persistir em `profile.json`. Promover `github.com/google/uuid v1.6.0`, já indireta, para dependência direta. Não habilitar o pool opcional de bytes aleatórios.
- Renomear perfil altera somente metadados visíveis e nunca muda `profileId`. Nome, caminho e diretório são detalhes internos.
- Formar o principal somente após autenticação bem-sucedida: `Principal{ProfileID, SessionID}`. Comparar sempre a tupla completa.
- Validar `sessionId` uma vez: identificador opaco, estável durante a vida do agente ou chat, não vazio, case-sensitive, entre 1 e 128 caracteres e sem caracteres de controle. Emitir outra credencial para a mesma tupla não muda `sessionId`; um novo agente ou chat recebe outro `sessionId`.
- Cookies, login e estado são compartilhados entre sessões do mesmo perfil; ownership de abas não é compartilhado entre agentes ou chats identificados por `sessionId` diferente.

### Credencial opaca

- Reutilizar token opaco com no mínimo 24 bytes de `crypto/rand`, retornado em texto puro uma única vez. Persistir e indexar somente SHA-256; manter comparação final em tempo constante.
- O registro autoritativo contém somente `sessionId`, `profileId`, `createdAt`, `status` e `tokenHash`; `sessionId` também é o handle usado para revogação e consulta, sem entidade paralela de credencial. O token não contém identidade, permissões nem handles. A credencial não expira por tempo, inatividade nem quantidade de uso; permanece válida até revogação manual.
- A emissão verifica que o perfil existe e registra a tupla `(profileId, sessionId)`. Não existe classe administrativa privilegiada nem permissão especial por operação.
- Preservar `Authorization: Session <opaque-token>`. Aceitar exatamente uma credencial nesse header. Nunca aceitar token em URL, query, cookie, corpo nem headers de identidade.
- Remover headers `X-PinchTab-*` recebidos antes da autenticação. Credencial ausente, malformada ou revogada retorna `401` genérico com `WWW-Authenticate: Session`.
- Falha ao ler estado autoritativo fecha o acesso. Nunca registrar token, hash ou causa de validação. Exigir TLS fora de loopback.
- Não existe expiração, idle timeout, max lifetime, renovação, `/renew`, rotação, predecessor nem família de credenciais. Reutilizar a mesma credencial durante toda a vida do agente ou chat.
- Revogação é exclusivamente manual. Revogar credencial não invalida bindings. Revogação retorna sucesso somente após commit durável e cancela somente conexões autenticadas por essa credencial.

### Única restrição: isolamento de abas

- A única restrição de autorização aplicada pelo PinchTab é impedir que uma tupla `(profileId, sessionId)` acesse uma aba pertencente a outra tupla.
- A sessão possui acesso integral e controle integral sobre todas as abas criadas ou legitimamente herdadas pela sua tupla `(profileId, sessionId)`. Pode executar qualquer operação PinchTab nessas abas, sem grants, scopes, matriz de permissões, allowlist de ações nem classificação de risco.
- Operações que não são limitadas a uma aba não recebem restrição por perfil, sessão, agente, chat, classe administrativa ou tipo de credencial.
- Não existem rotas exclusivas de administrador, overrides privilegiados, permissões por operação nem bloqueios de ferramentas. Autenticação identifica a sessão; não reduz a superfície funcional do PinchTab.
- Não aplicar quota, rate limit, contagem de comandos, limite de abas, conexões ou streams, cooldown, consumo de créditos, expiração, idle timeout, max lifetime ou qualquer limite de uso criado pelo PinchTab.
- Limites externos inevitáveis do navegador, processo ou sistema operacional podem causar falha técnica, mas o PinchTab não os converte em política de autorização.
- Uma sessão não acessa nem controla abas pertencentes a outra tupla. Handle alheio retorna somente `404 TAB_NOT_FOUND`, sem acesso ao target. Fora desse isolamento entre conjuntos de abas, o PinchTab não impõe restrição funcional ao agente ou chat.

### Binding e resolução de abas

- Persistir `TabBinding{Handle, Owner Principal, InstanceID, TargetID, Generation, State}`. `InstanceID` e `TargetID` são internos.
- Gerar `Handle` e `operation_id` independentes com UUIDv4. Handle nunca é raw target ID, nunca é reutilizado e nunca revela identidade.
- Manter registry autoritativo com `map[handle]TabBinding` e somente os índices necessários. Usar `sync.RWMutex`; alterações multiíndice ocorrem sob uma única fronteira atômica.
- Não adicionar Redis, banco, `sync.Map`, cache distribuído nem camada genérica de repositório sem necessidade medida.
- Toda rota HTTP, ferramenta MCP, WebSocket, stream, macro, lote ou proxy que alcance aba recebe um objeto resolvido, não raw `TargetID`.
- O resolver central autentica `Principal`, compara owner completo, valida estado e geração e então concede acesso integral e controle integral da aba à sessão proprietária.
- `create` e `list` são as únicas operações comuns sem handle existente. Remover fallback para primeira aba, aba atual global, única instância, raw target ID e `sessionId` global. O único uso autorizador de `sessionId` ocorre como segundo componente da tupla completa `(profileId, sessionId)`.
- Criação reserva `operation_id`; pop-up herda owner somente pela aresta opener→destino; substituição mantém handle, troca target e incrementa geração somente por evento antigo→novo confiável.
- URL, título, foco e proximidade temporal nunca definem ownership.
- Handle alheio, desconhecido, fechado, invalidado, em quarentena, stale ou perdido retorna `404 TAB_NOT_FOUND` uniforme, sem metadados e sem chamada ao target.
- Não criar transferência administrativa de ownership. Adoção ocorre somente nos eventos confiáveis definidos: create, opener verificado, replacement confiável e reconciliação persistida após restart.

### Persistência, reinício e migração

- Persistir credenciais, revogações, bindings, gerações e quarentena em snapshot versionado. Propagar erros de marshal, write, fsync e rename. Nunca informar sucesso antes do commit durável.
- Cada instância de navegador possui epoch não adivinhável. Após reinício, reativar binding somente quando target, perfil, instância e epoch forem reconciliados exatamente. Caso contrário, colocar em quarentena.
- Na primeira inicialização v2, sob lock exclusivo: fazer backup, enumerar perfis legados, gerar UUID, reescrever referências atomicamente e gravar marcador de schema e relatório old→new.
- Após commit, IDs antigos não são aceitos. Revogar credenciais antigas sem `profileId`. Colocar abas legadas sem owner comprovável em quarentena.
- Atualizar contratos de cliente/MCP junto com o servidor antes do corte. Tokens antigos e raw target IDs falham com erro estável de upgrade.
- Não manter dual-read, aliases nem fallback para `installationId`, profile ID antigo ou `sessionId` sem o `profileId` correspondente. Rollback usa binário anterior e backup pré-migração com navegadores parados.

### Transportes longos

- Não separar a superfície PinchTab em classes administrativas e de sessão. Toda credencial autenticada acessa a mesma superfície funcional; somente operações tab-scoped passam pelo isolamento de ownership.
- No handshake WebSocket ou stream tab-scoped, autenticar credencial e resolver handle e geração. Não criar timer de expiração. Registrar cancelamento somente por revogação manual, fechamento, quarentena, invalidação e mudança de geração.
- Antes de cada comando, validar novamente credencial, binding e geração. Antes de publicar resposta ou evento, confirmar geração.
- Revogação manual ou mudança de binding cancela contexto e encerra conexão com razão genérica. Polling pode existir somente como defesa adicional.

## Bibliotecas e primitivas

- Reutilizar `crypto/rand`, `crypto/sha256`, `crypto/subtle`, `sync.RWMutex`, `context.WithCancelCause` e snapshot do repositório, corrigindo erros hoje descartados.
- Promover somente `github.com/google/uuid v1.6.0` para dependência direta.
- Não adicionar `github.com/golang-jwt/jwt/v5`, `github.com/lestrrat-go/jwx/v3`, `github.com/go-jose/go-jose/v4`, JWKS, OIDC, Ed25519 nem biblioteca de sessão.

## Mapa confirmado de impacto — credenciais e identidade

### `internal/session`

- `internal/session/store.go:22-34` — `Session`: manter `ID` como `sessionId`, substituir `AgentID` por `ProfileID`, remover `LastSeenAt` e `ExpiresAt`; manter `TokenHash`, `Status`, `CreatedAt`, metadados e grants apenas enquanto existirem no contrato atual.
- `internal/session/store.go:52-59` — `Config`: remover `IdleTimeout` e `MaxLifetime`.
- `internal/session/store.go:62-69` — `LifecycleEvent`: transportar `ProfileID` e `SessionID`; remover razões de expiração e pruning.
- `internal/session/store.go:72-132` — `Store`, constantes e vocabulário de lifecycle: remover `lastTouchSave`, `DefaultIdleTimeout`, `DefaultMaxLifetime`, `StatusExpired`, `LifecycleReasonExpired`, `LifecycleReasonPruned` e manutenção de expiração.
- `internal/session/store.go:176-248` — `NewStore`, `applyConfig`, `Create`, `registerSession`: criar a credencial para `profileId`, manter `Session.ID` e não calcular `LastSeenAt` nem `ExpiresAt`.
- `internal/session/store.go:251-348` — `Authenticate`, `AuthenticateWithoutTouch`, `authenticate`, `Touch`: reduzir para hash opaco + status ativo; remover touch, expiração e autenticação dupla.
- `internal/session/store.go:360-458` — `Get`, `List`, `SetGrants`, `Revoke`, `UpdateConfig`: adaptar schema; `Revoke` permanece como única invalidação da credencial.
- `internal/session/store.go:460-583` — `PruneExpired`, `RunMaintenance`, `MaintenanceInterval`, `isExpired`, `pruneExpiredLocked`: remover.
- `internal/session/store.go:585-718` — `persistedSession`, conversões, `loadPersisted`, snapshot e `maybeSnapshotTouch`: persistir `profileId` e `sessionId`, remover timestamps de uso/expiração e nunca descartar sessão ativa por tempo.
- `internal/session/identifiers.go:5-29` — `generateToken`, `LooksLikeID`, `LooksLikeToken`: preservar token opaco CSPRNG e distinção entre token e `sessionId`.
- `internal/session/context.go` — `WithSession`, `FromRequest`: carregar `Session` autenticada com `ProfileID` e `ID`/`SessionID`.
- `internal/session/routes.go:10-27` — preservar create/list/me/get/revoke; não criar renew ou rotate.

### API, CLI e servidor

- `internal/dashboard/agent_session_api.go:16-273` — `SessionAPI`, `handlerFor`, `handleCreate`, `handleList`, `handleGet`, `handleMe`, `handleRevoke`: trocar `agentId` por `profileId`, remover `expiresAt`, validar perfil e preservar retorno único do token bruto.
- `cmd/pinchtab/cmd_session.go:17-124` — `sessionCreateResult`, `printSessionCreated`, create/info: substituir `--agent-id` por `--profile-id`; manter token somente na saída de criação.
- `internal/cli/hints.go:37` — atualizar exemplo de criação.
- `internal/server/server.go:93-125` — construção do store/API, hint de startup e lifecycle: remover configuração temporal e manter cleanup somente por revogação manual.

### Configuração

- `internal/config/config_types.go:153-163,300-330` — remover `IdleTimeout`, `MaxLifetime`, `idleTimeoutSec` e `maxLifetimeSec` dos modelos runtime e arquivo.
- `internal/config/config_file_json.go:193-202`, `internal/config/config_file_marshal.go:280-285,569-573`, `internal/config/config_load.go:267-271,613-617` — remover serialização, defaults e carregamento dos limites temporais.
- `internal/config/editor_get.go:250-264`, `internal/config/editor_set.go:325-350`, `internal/config/validate.go:353-391` — remover leitura, escrita e validação dessas chaves.
- `internal/dashboard/session_config.go:37-47`, `internal/dashboard/config_api.go:107-114,248-252` — reduzir adapter e atualização dinâmica à configuração restante.

### Middleware, clientes e identidade confiável

- `internal/authn/request.go:11-54` — preservar `Authorization: Session <opaque-token>`.
- `internal/handlers/middleware.go:233-267` — autenticar uma vez, remover touch/expiração e propagar somente `profileId` e `sessionId` confiáveis.
- `internal/handlers/middleware_session_grants.go:35-55` — remover restrição por grants das operações PinchTab; ownership de aba fica no resolver.
- `internal/activity/context.go:20-49` — tratar `HeaderPTProfileID` + `HeaderPTSessionID` como identidade; remover `HeaderAgentID` dos caminhos de autorização.
- `internal/mcp/client.go:49-68,94-109` — preservar token Session e remover `X-Agent-Id: mcp` como identidade ou roteamento.
- `cmd/pinchtab/cmd_cli_runtime.go:151-220`, `cmd/pinchtab/tab_state.go:30-38`, `cmd/pinchtab/cmd_cli_register.go:487-490` — preservar fonte de token e remover fallback por `--agent-id`/`PINCHTAB_AGENT_ID`.

### Routing, lifecycle e limites

- `internal/orchestrator/bindings.go:9-230` — substituir mapas paralelos de sessão/agente por chave `Principal{ProfileID, SessionID}`; remover `ResolveAgent`, `BindAgent`, `ClearAgent`, `PruneAgents`, TTL e LRU.
- `internal/orchestrator/orchestrator.go:241-269` — remover manutenção de TTL de 1 hora e limite de 10.000 agentes, preservando manutenção não relacionada em fluxo separado.
- `internal/orchestrator/route.go:268-355` — `resolveIdentityBinding`, `sessionIDForRouting`, `allowCrossInstance`: resolver somente principal autenticado completo; remover fallback por agente.
- `internal/orchestrator/proxy.go:442-459` — registrar um único binding do principal e ownership da aba.
- `internal/orchestrator/session_lifecycle.go:22-45` — limpar bindings e abas somente após revogação manual; usar principal completo.
- `internal/handlers/current_tab.go:13-136,172-200` — substituir escopos session/agent por principal; remover cap 5.000, LRU, `SetCap` e `evictExcessLocked`.
- `internal/handlers/session_tabs.go:24-65` — tornar fechamento interno e lookup de abas dependentes do principal completo.

### Perfil e tipos públicos já envolvidos

- `internal/ids/ids.go:10-30`, `internal/profiles/profiles_validation.go:38-40`, `internal/profiles/profiles.go:197-207` — fonte atual do `profileId`; será substituída pelo UUID persistido no mapa de migração.
- `internal/api/types/types.go:89-94,125-134,226-230`, `internal/orchestrator/handlers_instances.go:22-28,250-260`, `internal/orchestrator/instance_launch.go:108-110` — alinhar tipos públicos, launch e resolução ao `profileId` estável.
- `internal/activity/activity.go:44-52,80-84`, `internal/activity/api.go:86-98` — observar e filtrar pela tupla `profileId` + `sessionId`; `agentId` não participa de autorização.

## Mapa confirmado de impacto — perfis e migração

### Identidade legada e metadados persistidos

- `internal/ids/ids.go:10-22,46-52` — `Manager.ProfileID`, `hashID`: parar de gerar `profileId` a partir do nome e dos primeiros 8 hex de SHA-256; manter `Manager.InstanceID` compatível com o UUID recebido.
- `internal/profiles/profiles_validation.go:11-39` — `profileID(name)`: remover como fonte de identidade nova; limitar ao reconhecimento legado durante migração.
- `internal/profiles/profiles.go:26-31` — `ProfileMeta.ID`: persistir `prof_<UUIDv4>` como identidade que não muda.
- `internal/profiles/identity.go:100-169` — `readProfileMeta`, `readProfileMetaForUpdate`, `writeProfileMeta`, `writeProfileMetaRoot`, `profileMetaJSON`: preservar leitura estrita e tornar toda gravação de identidade atômica, inclusive import.
- `internal/profiles/profiles.go:143-194,212-258` — `List`, `profileInfo`: remover backfill somente em memória; migração explícita grava UUID antes do uso normal.
- `internal/profiles/profiles.go:261-287` — `FindByID`: resolver UUID persistido; aceitar ID legado somente dentro da fase de migração, sem alias permanente após corte.
- `internal/profiles/profiles.go:100-122,197-210` — `findProfileDirByName`, `trustedProfileMeta`: descobrir layouts legados e aceitar diretório cujo basename corresponda ao UUID persistido; não confiar em nome como ownership.

### Criação, importação e rename

- `internal/profiles/profiles_crud.go:15-30` — `preflightProfileDestination`: receber ou alocar um UUID uma única vez; não derivar destino do nome.
- `internal/profiles/profiles_crud.go:33-117` — `Import`, `ImportWithMeta`: persistir o mesmo UUID retornado pela importação e não recalcular ID.
- `internal/profiles/profiles_crud.go:120-148` — `Create`, `CreateWithMeta`: alocar UUID, criar armazenamento e sidecar com a mesma identidade.
- `internal/profiles/handlers.go:112-172` — `handleCreate`, `handleImport`: responder e auditar o UUID retornado pelo storage; import também expõe o ID estável.
- `internal/profiles/profiles_crud.go:271-315` — `Rename`: alterar somente `Name` e metadados visíveis; preservar ID e diretório de identidade.
- `internal/profiles/handlers.go:359-402` — `handleUpdateByID`: responder e auditar o ID original persistido após rename.
- `internal/profiles/handlers.go:16-57`, `internal/bridge/api.go:247-264`, `internal/api/types/types.go:9-29,187-197` — tipos JSON já aceitam string UUID; não renomear campos.

### Instâncias, attach e recuperação

- `internal/orchestrator/instance_launch.go:108-109,137-146,219-250` — `Launch`: obter `ProfileID` do `ProfileManager`; nunca recalcular pelo nome.
- `internal/orchestrator/instance_attach.go:23-77,116-144,209-225` — attach externo e CDP: obter UUID de perfil persistido quando houver perfil; definir identidade efêmera separada sem contaminar perfil persistido.
- `internal/orchestrator/child_config.go:36-49,78-90` — reescrever ou regenerar `.pinchtab-state/config.json` quando a migração alterar basename do storage.
- `internal/server/server.go:59-75,390-408` — startup e `profileInstanceHolder`: concluir migração antes de criar `ProfileManager`/orchestrator e comparar somente UUID estável.
- `internal/bridge/profile_lock.go:370-395` — quarentena e recriação: preservar ou restaurar `profile.json` com o mesmo UUID.

### Compatibilidade e corte

- `internal/orchestrator/handlers_profiles.go:12-22` — `resolveProfileName`: durante migração, resolver ID legado/nome para o perfil; após commit, contrato novo usa UUID.
- `internal/orchestrator/handlers_instances.go:22-30,239-282` — `startInstanceRequest`, `startInstanceWithRequest`: aceitar UUID no mesmo campo `profileId`; remover documentação e dependência de `prof_XXXXXXXX` legado.
- `internal/api/types/types.go:226-231`, `internal/bridge/api.go:306-309` — atualizar comentários e contratos públicos para `prof_<UUIDv4>`.
- `internal/orchestrator/handlers.go:56-76`, `internal/profiles/handlers.go:73-87,307-356` — preservar formato das rotas; eliminar alias antigo após o corte concluído.
- `internal/cli/actions/actions_system.go:114-125`, `internal/cli/actions/actions_instance.go:11-20` — nenhuma mudança estrutural; validar e encaminhar UUID como string.

### Testes unitários legados a remover

- `internal/profiles/profiles_test.go:25-30,427-440,865-893,911-985,1127-1137,1199-1240,1250-1277` — remover testes unitários que cristalizam diretório derivado do nome, ID mutável no rename, backfill sem gravação e compatibilidade permanente.
- `internal/bridge/profile_lock_test.go:370-393` e testes do orchestrator que calculam `profileID(name)` — remover os testes unitários afetados; comprovar migração, restart e rename pelo fluxo funcional instalado.

## Execução contínua até o binário validado

- A aprovação deste plano autoriza todas as alterações locais necessárias no repositório, remoção dos testes unitários afetados, migração de dados de teste, build, geração de binários, inicialização da instância candidata e validação funcional. Não pedir autorização ou decisão intermediária.
- Preservar os arquivos não relacionados já existentes no workspace: `.idea/dictionaries/project.xml`, `.run/tests/Profile-Ownership-F18.run.xml` e `PREFERENCIAS-OSMAR.md`.
- Não executar testes unitários. Usar diagnósticos do IDE, compilação, validações de integração existentes e uso funcional do binário real.
- Usar a configuração nativa `BUILD - All Platforms`, que executa `go run ./scripts/build-all-platforms` e produz seis executáveis. O artefato Windows local obrigatório é `bin/windows-amd64/pinchtab.exe`.
- Antes de iniciar a candidata, verificar PID, executável, linha de comando, porta e diretório de estado das instâncias existentes. Executar a candidata em porta e estado isolados; não parar nem reutilizar instância humana, DSH ou infraestrutura compartilhada.
- Preparar estado funcional com dois perfis e pelo menos três sessões: duas sessões no mesmo perfil e uma sessão em outro perfil. Cada sessão cria pelo menos duas abas próprias.
- Antes da primeira operação MCP, comprovar que o registro MCP de projeto aponta para a instância iniciada por `C:\utc\dev\pinchtab\bin\windows-amd64\pinchtab.exe`: registrar endpoint, porta e `PINCHTAB_CONFIG`; chamar `list_tabs`; registrar o `instanceId`; correlacioná-lo com PID, executável e linha de comando da candidata. Instância gerenciada pelo plugin ou qualquer instância sem essa correlação não valida o build e deixa o cenário `BLOCKED`. Seguir `docs/guides/agent-functional-validation.md`.
- Validar pelo binário candidato e pelo cliente PinchTab real: emissão da credencial opaca, persistência apenas do hash, create/list/navigate/snapshot/click/fill/eval/close/stream nas abas próprias e ausência de grants, scopes, quotas, rate limits, expiração e renew.
- Validar isolamento: cada `(profileId, sessionId)` lista e controla integralmente somente suas abas; handle alheio retorna `404 TAB_NOT_FOUND` sem chamada ao target; operações fora de abas funcionam igualmente para todas as sessões autenticadas.
- Validar lifecycle: passagem de tempo, inatividade e volume de comandos não invalidam credencial nem conexão; revogação manual bloqueia a credencial; nova credencial da mesma tupla recupera os bindings persistidos; outra sessão da mesma tupla não é revogada por associação.
- Validar perfil: create/import produz `prof_<UUIDv4>`; rename e reinício preservam o ID; migração converte perfil legado uma única vez; ID legado e raw target ID deixam de autorizar após o corte.
- Validar restart: encerrar somente a instância candidata após revalidar seu PID e porta, confirmar saída, iniciar o mesmo binário com o mesmo estado e comprovar persistência de perfis, credenciais, revogações, bindings, gerações e quarentena.
- Validar DDD/SOLID na implementação final: domínio independente dos transportes, resolver único para operações tab-scoped, ausência de modelos concorrentes e ausência de interfaces ou camadas sem consumidor real.
- Recolher evidências funcionais de cada cenário: request/response sem segredos, IDs envolvidos, resultado observado, logs delimitados e caminho/hash/tamanho do binário. Build ou health check isolado não conclui o trabalho.
- Corrigir automaticamente falhas recuperáveis e repetir somente o cenário afetado e a regressão funcional necessária. Parar apenas por impedimento externo real, informação exclusivamente humana ou efeito externo não autorizado.

## Mapa confirmado de impacto — ownership e superfície de abas

### Registro interno e handles opacos

- `internal/ids/ids.go:41` — `Manager.TabIDFromCDPTarget`: deixar de retornar raw CDP target ID; IDs públicos passam pelo registry opaco.
- `internal/bridge/tab_handle.go:14-18` — `TabHandle`, `NewTabHandle`: manter wrapper de contexto interno; não confundir com handle público.
- `internal/bridge/tab_manager.go:32,159-171,332-352` — `TabManager`, `CreateTab`, `CreateTabInBrowserContext`, `createTab`, `FocusTab`, `Execute`: armazenar targets internos e registrar/resolver handle externo com owner.
- `internal/bridge/tab_lookup.go:21,86,128` — `TabContext`, `ListTargets`, `CurrentTabID`: remover adoção implícita e fallback global; aceitar target somente após resolver handle e owner.
- `internal/bridge/tab_adopt.go:12` — `adoptExistingTarget`: atribuir owner somente com causa confiável; target sem owner entra em quarentena.
- `internal/bridge/tab_scope.go:5-24` — `RecordTabScope`, `TabsOnlyUsedByCreator`: substituir metadata de creator pelo ownership autoritativo do registry.

### Lifecycle de aba

- `internal/bridge/tab_auto_switch.go:22-106` — `pendingClickSlot`, `markPendingClick`, `claimPendingPopup`, `autoSwitchSession`: popup herda o principal do opener antes de ficar disponível.
- `internal/bridge/tab_popup_guard.go` — listener de target criado: impedir adoção global; target sem opener confiável fica em quarentena.
- `internal/bridge/tab_close.go` — `CloseTab`, `CloseTabWithReplacement`, `closeRequestedTarget`, `prepareReplacementTab`: validar owner, preservar handle e incrementar geração no replacement; remover mapping somente após close confirmado.
- `internal/bridge/tab_cleanup.go` — remover mappings e índices de targets mortos/stale.
- `internal/bridge/tab_initial.go`, `tab_autoclose.go`, `tab_budget.go`, `tab_policy.go`, `tab_state.go` — filtrar lifecycle pelo owner; remover budgets e políticas que limitem uso do agente, preservando apenas integridade técnica externa.

### Handlers HTTP

- `internal/handlers/current_tab.go:171` — `currentTabScopeFromRequest`: usar somente `Principal{ProfileID, SessionID}`.
- `internal/handlers/activity_helpers.go:12-147` — `tabContext`, `tabContextWithHeader`, `tabScopeTracker`, `markCreatedTab`, `setCurrentTabForRequest`, `scopedCurrentTabForRequest`: tornar este o ponto único de resolução HTTP e registro de ownership.
- `internal/handlers/tab_lifecycle.go:17-61` e handlers de close/focus — create registra owner e retorna handle; focus/close resolvem owner antes do bridge.
- `internal/handlers/health_tabs.go` — list retorna apenas handles do principal e current tab do mesmo owner.
- `internal/handlers/session_tabs.go` — fechar exatamente o conjunto de bindings do principal, sem inferir por creator scope.
- `internal/handlers/state_tab.go` e action handlers — continuar chamando o helper central; não acessar bridge diretamente por raw ID.

### Orchestrator e routing

- `internal/orchestrator/bindings.go:13-195` — substituir mapas session/agent por registry `handle -> {Principal, InstanceID, TargetID, Generation, State}` e índices por principal.
- `internal/orchestrator/route.go:22-360` — `RoutingDecision`, `WrapShorthand`, `routeByTabOwner`, `resolveIdentityBinding`, `routeToInstanceID`, `allowCrossInstance`, `proxyToInstanceForRoute`: somente resolver handle autenticado; remover fallback de uma instância, agent/global e scan permissivo.
- `internal/orchestrator/tab_extract.go` — manter campo wire `tabId`, mas tratá-lo como handle opaco em path, query e body.
- `internal/orchestrator/proxy.go` — `proxyToSelectedInstance`, `handleProxyResponseHeaders`: converter target interno retornado pelo child em handle do owner; nunca expor target raw.
- `internal/orchestrator/tabs_cache.go` — cache interno pode guardar targets; resposta pública sempre filtra pelo owner e converte para handles.
- `internal/instance` locator/manager — indexar publicamente por handle; lookup de raw target permanece interno.
- `internal/orchestrator/handlers_tabs.go` — open e dashboard proxy retornam handle, não raw target ID.

### MCP, streams e WebSocket

- `internal/routes/routes.go:163-165,211-212,272-287` — aplicar resolver a toda rota tab-scoped e owner-filter em screencast/listagens.
- `internal/handlers/network.go`, `internal/handlers/network_export_stream.go` — resolver owner antes de abrir SSE e revalidar geração durante stream.
- `internal/handlers/screencast.go` — remover fallback para primeiro target global e resolver somente handle próprio.
- `internal/mcp/handlers.go:25,56-57`, `internal/mcp/handlers_navigation.go`, `internal/mcp/handlers_tabs.go` — preservar handle opaco e token Session; MCP nunca recebe target raw.
- `internal/proxy/instance_forwarder.go` — rotear SSE/WebSocket pelo handle antes do túnel; URLs CDP internas não são handles de autorização.

### Quarentena correta

- `internal/bridge/runtime/recovery.go:84-93` e `internal/bridge/profile_lock.go:381-404` tratam corrupção de perfil em disco e não devem ser reutilizados.
- Criar estado de quarentena de tab binding separado para target sem owner ou não reconciliado após restart.
- `internal/bridgeregistry/registry.go` registra processos bridge; não usar para ownership de abas.

## Mapa confirmado de impacto — remoção de restrições

### Grants e matriz de permissões

- `internal/session/grants.go:10-82` — remover vocabulário `Grant*`, normalização e `ValidateGrants`.
- `internal/session/store.go:22-34,390-406,585-638` — remover `Session.Grants`, `SetGrants` e grants persistidos.
- `internal/dashboard/agent_session_api.go:86-149` e `cmd/pinchtab/cmd_session.go` — remover request, flags e output de grants/expiry.
- `internal/handlers/middleware_session_grants.go:12-206+` — remover recusa, diagnósticos, lista de rotas administrativas e toda a matriz de matchers.

### Classes administrativas e cookies privilegiados

- `internal/authn/request.go:10-57` — deixar `Session` como credencial operacional; exceções públicas permanecem explícitas.
- `internal/handlers/middleware.go:201-318` — remover branches bearer/cookie privilegiados, touch e elevação; autenticação converge para token opaco.
- `internal/dashboard/auth_api.go:17-207` — remover login administrativo por server token e `/api/auth/elevate` quando a superfície migrar para `Session`.
- `internal/handlers/middleware_cookie_auth.go:28-98` — remover allowlist e exigência de elevação por rota.
- `internal/browsersession/session.go:15-325` — remover sessão dashboard temporal, elevação e lifecycle paralelo.
- `internal/config/config_types.go:153-169,320-341`, `internal/config/config_file.go:54-60,163-178`, `internal/config/config_load.go:267-278,590-604`, `internal/dashboard/session_config.go:10-28` — remover configuração dessa classe paralela.

### Expiração e polling temporal

- `internal/session/store.go:22-718` — remover `LastSeenAt`, `ExpiresAt`, timeouts, touch, pruning, manutenção e persistência temporal; preservar apenas revogação manual.
- `internal/handlers/middleware.go:40-103,251-318` — remover polling motivado por expiração. Cancelamento primário usa lifecycle; eventual polling defensivo verifica somente revogação/binding.
- Não existe `/renew` no código atual; não criar rota, método ou documentação de renew.

### Rate limits, quotas e caps

- `internal/handlers/middleware_ratelimit.go:14-135` — remover limite de 8 streams e 3.000 requests/10s/IP, contadores e janitor.
- `internal/server/front_door_metrics.go:26-43` e wiring equivalente de instance server — retirar `RateLimitMiddleware`.
- `internal/authn/rate_limit.go:8-149` — remover limiter de login junto com a classe administrativa.
- `internal/bridge/tab_manager.go:182-198`, `internal/bridge/tab_budget.go:56-98` — remover `MaxTabs`, rejeição/eviction e reconciliação por budget.
- `internal/handlers/current_tab.go:35-138` — remover cap 5.000 e LRU.
- `internal/orchestrator/orchestrator.go:240-269`, `internal/orchestrator/bindings.go:197-230` — remover TTL de 1 hora e cap 10.000.
- Limites de payload necessários para integridade técnica, memória finita e proteção contra falha física não são autorização nem quota de agente. Mantê-los somente quando o código demonstra limite técnico inevitável; remover qualquer classificação por credencial, perfil ou operação.

### Flags de capacidade e bloqueios de ferramentas

- `internal/routes/routes.go:10-56,117-222` — remover `Capability`, metadata `Cap*` e códigos de endpoint desabilitado; preservar catálogo e `TabScoped`.
- `internal/config/config_types.go:25-47`, `internal/config/config_file.go:35-44,84-109`, `internal/config/config_file_json.go:85-111`, `internal/config/config_load.go:188-210,472-520`, editores/marshal/workflow — remover flags `Allow*` que bloqueiam evaluate, macro, screencast, download, cookies, network intercept, memory, upload, clipboard e state export.
- `internal/config/config_methods.go:10-38`, `internal/handlers/security.go:12-100` — remover reflexão de capacidades e respostas 403 por operação desabilitada.
- Remover early returns de flags em `internal/handlers/evaluate.go`, `actions.go`, `record_handlers.go`, `screencast.go`, `download.go`, `upload.go`, `state.go`, `state_capture.go`, `storage.go`, network, cookies, memory e clipboard.
- `internal/mcp/tools.go` e catálogos gerados — remover descrições “Needs security.allow…” e refletir a superfície integral.
- `internal/bridge/route_rules.go:175-241`, `internal/bridge/tab_policy.go:15-108` e IDPI: remover políticas internas que bloqueiam ações com base em classe/capacidade; preservar somente falhas técnicas e segurança externa explicitamente imposta pelo navegador/SO.

### Ownership que substitui as restrições

- `internal/orchestrator/proxy.go:18-88` — remover resolução global e fallback para única instância; exigir resolver `Principal + Handle` antes do forward.
- `internal/orchestrator/bindings.go:17-128` — preservar a intenção de ownership, migrada para principal completo, binding persistido, handle opaco, geração e estado.
- `internal/orchestrator/proxy.go:442-459` — substituir `BindSession`/`BindAgent`/`OwnSessionTab` por uma mutação atômica do binding.
- `internal/handlers/current_tab.go:171-199`, `internal/orchestrator/route.go:268-355` — remover fallbacks agent/global/current/only-instance.
- `internal/orchestrator/session_lifecycle.go:22-100` — revogação cancela conexões da credencial, mas não apaga ownership nem fecha abas.

### Testes unitários a remover

- Remover testes unitários de grants/admin 403, expiração/touch/pruning, rate/stream caps, capability disabled, max tabs/LRU, cookies/elevation e IDs mutáveis.
- Remover especificamente `internal/handlers/middleware_session_grants*_test.go`, `internal/server/agent_session_grants_test.go`, testes de expiry/lifecycle/store do pacote session, `internal/handlers/middleware_stream_auth_test.go`, testes de rate limit, auth/session dashboard, capability refusal/route metadata/security config, tab budget e current-tab cap.
- Substituir a comprovação somente por cenários de integração e validação funcional no binário real descritos neste plano.

## Sequência de implementação

### Tarefa 1 — Congelar contratos e cobertura

- Inventariar rotas HTTP, ferramentas MCP, WebSockets, streams e proxies que aceitam aba ou alcançam target.
- Definir `Principal`, `Credential`, `TabBinding`, estados, erros, versão de protocolo e formato do snapshot.
- Remover os testes unitários existentes no escopo alterado e não criar testes unitários novos. Validar regras de segurança, persistência, migração, concorrência, resolver, middleware e lifecycle por cenários de integração e ponta a ponta no artefato real.

### Tarefa 2 — Tornar perfil estável e migrar estado

- Persistir UUID de perfil imutável e separar nome e caminho da identidade.
- Implementar migração v2 atômica, backup, marcador de schema, relatório, quarentena e rollback.
- Remover o ID de perfil de 8 hex como identidade de autorização e remover fallbacks antigos.

### Tarefa 3 — Evoluir credencial opaca

- Adicionar `ProfileID` ao registro cujo `ID` é o `sessionId`; não criar um `CredentialID` separado sem consumidor comprovado. Remover expiração, idle timeout, max lifetime, renovação e rotação. Migrar o campo legado usado para identificar agente ou chat para `SessionID` sem preservar `AgentID` como identidade paralela.
- Corrigir persistência silenciosa e adicionar cancelamento por lifecycle.
- Implementar emissão com validação da existência do perfil e registro da tupla `(profileId, sessionId)`, sem classe administrativa.

### Tarefa 4 — Implementar registry e resolver único

- Persistir bindings e índices sob uma única fronteira de concorrência.
- Implementar create, list, popup, replacement, close, invalidation e quarantine.
- Gerar handles opacos e remover acesso comum por raw target ID.

### Tarefa 5 — Integrar todos os transportes

- Colocar principal tipado no contexto após autenticação.
- Exigir resolver em HTTP, MCP, WebSocket, stream, lote e proxy.
- Usar a mesma superfície funcional para todas as credenciais autenticadas; aplicar resolver somente às operações tab-scoped.
- Verificar o censo completo das operações de aba durante revisão de integração e validação ponta a ponta, sem teste unitário dedicado.

### Tarefa 6 — Atualizar plugin e cortar protocolo

- Fazer o cliente/plugin fornecer o perfil escolhido e o `sessionId` confiável que identifica o agente ou chat na emissão; depois usar apenas a credencial emitida e handles opacos.
- Atualizar cliente/MCP e servidor no mesmo corte e falhar rapidamente diante do contrato legado. Remover ownership, cache e fallback locais.
- Não manter convivência indefinida entre contratos.

### Tarefa 7 — Validar artefato real

- Não criar nem manter testes unitários. Remover os testes unitários afetados pela implementação e validar credencial opaca sem expiração, ausência de limites de uso, migração, isolamento da tupla, registry, persistência, middleware e lifecycle por integração e ponta a ponta.
- Gerar o binário local e validar pelo cliente PinchTab real contra a instância candidata isolada. Não instalar no DSH nem alterar a instância gerenciada pelo DSH neste escopo.
- Repetir cenários relevantes após reinício e recuperação. Build, mock, health check e relato não substituem validação ponta a ponta.

## Critérios de aceite DDD e SOLID

- O domínio usa a linguagem que vale como padrão: `Principal`, `Credential`, `TabBinding`, `BindingState`, `ProfileID`, `SessionID`, `Handle` e `Generation`. Transporte, armazenamento e plugin não criam modelos concorrentes para os mesmos conceitos.
- Regras e invariantes de ownership ficam no domínio e no resolver central. Handlers HTTP, MCP, WebSocket e plugin somente adaptam entrada e saída; não decidem ownership, perfil, geração, quarentena ou revogação.
- Cada componente possui uma responsabilidade real: credencial autentica e controla lifecycle; registry mantém bindings; resolver aplica exclusivamente o isolamento de abas; persistência grava estado; transporte expõe contratos. Não existe domínio de permissões administrativas.
- A direção das dependências parte dos adaptadores para os contratos do domínio. O domínio não depende de HTTP, MCP, WebSocket, CDP, plugin, formato de snapshot nem detalhes de processo.
- Alterar transporte ou persistência não duplica nem modifica regras de ownership. Adicionar uma operação tab-scoped reutiliza o mesmo principal e resolver, sem novo caminho de autorização.
- Interfaces existem somente em fronteiras com mais de uma implementação real ou substituição necessária. Não criar interface por struct, camada genérica, repository genérico, service vazio, DTO duplicado nem abstração sem consumidor comprovado.
- Alterações atômicas preservam invariantes completas de credencial e binding. Nenhum componente observa owner, target, geração, estado ou índices parcialmente atualizados.
- Erros do domínio são estáveis e traduzidos uma vez pelos adaptadores. O domínio não conhece status HTTP nem envelopes MCP.
- Revisão arquitetural e uso funcional no artefato instalado comprovam estes critérios. Build, inspeção, mock e testes unitários não substituem o aceite.

## Critérios de aceitação mínimos

1. O mesmo `sessionId` em perfis distintos e `sessionId` distintos no mesmo perfil não acessam handles alheios. Emitir outra credencial para a mesma tupla preserva o ownership; iniciar outro agente ou chat cria outro `sessionId`. `installationId` não altera autorização.
2. Criar ou importar perfil atribui UUID; renomear e reiniciar preservam `profileId`. Migração com falha deixa backup restaurável e nunca aceita alias antigo após commit.
3. Token bruto aparece somente na emissão. Persistência contém apenas hash. Token ausente, alterado e revogado retorna `401` uniforme. Passagem de tempo, inatividade e volume de uso não invalidam a credencial.
4. Não existem `/renew`, expiração, idle timeout, max lifetime, rotação, predecessor nem família de credenciais. Revogação manual de uma credencial não revoga outra do mesmo principal nem invalida bindings.
5. `create` retorna handle diferente do target ID. Binding persistido contém owner completo, instância, target, geração e estado.
6. Handle estrangeiro, desconhecido, fechado, invalidado, em quarentena, stale e perdido retorna `404 TAB_NOT_FOUND`; evidência de integração prova zero chamadas ao target.
7. Pop-up herda somente por opener verificado; replacement usa evento confiável e incrementa geração. URL, título, foco e tempo nunca atribuem ownership.
8. Concorrência real de resolve, close e replacement não expõe índices parciais durante validação de integração e ponta a ponta.
9. Headers de identidade falsos são removidos e rotas tab-scoped exigem principal completo. Não existem rotas administrativas exclusivas nem rejeição por classe de credencial.
10. HTTP, MCP e WebSocket produzem o mesmo contrato. Evidência de revisão e integração cobre toda operação tab-scoped.
11. Revogação manual da credencial da conexão, close, quarentena, invalidação e mudança de geração encerram stream e WebSocket no limite definido e não deixam goroutines. Tempo, inatividade e volume de uso não encerram conexões; revogar outra credencial da mesma tupla não encerra a conexão atual.
12. Credenciais antigas e raw target IDs falham com comportamento de upgrade documentado; cliente/MCP compatível funciona ponta a ponta; não existe fallback para `installationId`, profile ID antigo nem `sessionId` isolado.
13. Falha forçada de persistência faz emissão, revogação e mutação de binding falharem sem publicar estado não commitado.
14. Reinício preserva credenciais, revogações, bindings, gerações, IDs de perfil e quarentena sem alterar dados de navegador não relacionados.

## Registro de validação funcional

- Estruturar cada cenário com identificador, objetivo, precondições, dados preparados, passos, resultado esperado, resultado observado e evidência. Esse formato usa a ISO/IEC/IEEE 29119-3 apenas como referência de documentação de testes; não declara conformidade integral.
- Registrar em todo cenário MCP: caminho, tamanho e SHA-256 de `C:\utc\dev\pinchtab\bin\windows-amd64\pinchtab.exe`; PID e linha de comando; endpoint, porta e `PINCHTAB_CONFIG`; namespace MCP; `instanceId` observado por `list_tabs`; correlação que comprova que a candidata processou as operações. Sem essa prova, o resultado é `BLOCKED`, não aprovado.
- Registrar separadamente execução inicial, restart, migração, revogação e isolamento cruzado para que cada resultado seja repetível e auditável.
- Não incluir token bruto, hash de token, cookies ou dados privados nas evidências.

## Fontes de validação

- ISO/IEC/IEEE 29119-3: https://ieeexplore.ieee.org/document/9591577/
- RFC 6750: https://www.rfc-editor.org/rfc/rfc6750.html
- RFC 7009: https://www.rfc-editor.org/rfc/rfc7009.html
- RFC 7662: https://www.rfc-editor.org/rfc/rfc7662.html
- RFC 9700: https://www.rfc-editor.org/rfc/rfc9700.html
- RFC 6455: https://www.rfc-editor.org/rfc/rfc6455.html
- OWASP Session Management Cheat Sheet: https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html
- `github.com/google/uuid`: https://pkg.go.dev/github.com/google/uuid#NewString
- `sync.RWMutex`: https://pkg.go.dev/sync#RWMutex
- `context.WithCancelCause`: https://pkg.go.dev/context#WithCancelCause
