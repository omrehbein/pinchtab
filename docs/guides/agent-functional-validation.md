# Validação funcional do agente com o binário gerado

Este documento define o procedimento obrigatório para uma validação funcional realizada por agente através dos MCPs do PinchTab. Ele complementa [TESTING.md](../../TESTING.md), o [contrato de configuração](../../tests/e2e/CONFIGURATION.md) e o [modelo de relatório](../../tests/e2e/TEST_TEMPLATE.md).

## Artefato obrigatório

No Windows AMD64, a validação do build deve usar exclusivamente `C:\utc\dev\pinchtab\bin\windows-amd64\pinchtab.exe`, produzido pela configuração IntelliJ `BUILD - All Platforms`. Binário temporário de configuração Application, cópia renomeada, build avulso, artefato publicado anterior e instância gerenciada pelo plugin não validam o build atual.

## Verificação inicial obrigatória

Antes da primeira operação funcional pelo MCP:

1. Executar `BUILD - All Platforms` e registrar caminho, tamanho e SHA-256 do artefato Windows AMD64.
2. Inspecionar as instâncias PinchTab existentes e preservar DSH, plugin, perfis humanos e processos não relacionados.
3. Iniciar pelo console do IntelliJ exatamente o binário gerado, com configuração, estado e porta exclusivos do cenário.
4. Registrar e conferir PID, caminho do executável, linha de comando, `PINCHTAB_CONFIG`, porta e propriedade do endpoint. Confirmar a saída do predecessor antes de qualquer substituição.
5. Conferir a configuração do MCP de projeto usada no cenário. O endpoint configurado deve apontar para a porta da candidata. Uma configuração que aponta para o plugin, para outro servidor ou para um artefato anterior torna o cenário `BLOCKED`.
6. Executar `list_tabs` pelo MCP selecionado e registrar o `instanceId` observado. Correlacionar esse identificador com a instância candidata usando endpoint, porta, configuração e processo já verificados. O `instanceId` isolado não prova qual binário recebeu a solicitação.
7. Somente depois dessa correlação executar navegação, leitura e controle de abas. Após cada ação de resultado incerto, observar o estado antes de repetir.
8. Para validar fechamento em massa, abrir pelo menos duas abas, executar `pinchtab_close_tab({"all":true})` e comprovar `closed=2`, `failed=0` e inventário vazio. A resposta pode conter somente handles opacos que já estavam visíveis no inventário anterior.
9. Repetir o contrato pela CLI gerada com `pinchtab close --all` e `pinchtab tabs close --all`; `tabId` combinado com `--all` deve ser recusado antes da solicitação.

## Credencial local para o MCP

O agente deve usar o Run assim:

1. Confirmar que `[BUILD - All Platforms](../../.run/build/All-Platforms.run.xml) terminou com exit code `[0] e que existe `[C:\utc\dev\pinchtab\bin\windows-amd64\pinchtab.exe].
2. Confirmar que o servidor local de teste está ativo no endpoint configurado pelo Run, por padrão `[http://127.0.0.1:19867], usando `[.tools/pinchtab-debug/config.json]. Não iniciar nem alterar a instância gerenciada pelo plugin.
3. Executar pelo IntelliJ a configuração `[RUN - Generate Test Session Credential](../../.run/tests/Generate-Test-Session-Credential.run.xml) e exigir exit code `[0]. O Run chama `[scripts/testing/generate-test-session.ps1](../../scripts/testing/generate-test-session.ps1), reutiliza ou cria o perfil sintético `[session-auth-functional] e cria uma sessão ativa rotulada `[fixed-local-tests].
4. Ler localmente `[.tools/pinchtab-debug/test-session.env] sem imprimir seu conteúdo. Extrair `[PINCHTAB_SESSION], `[PINCHTAB_SESSION_ID], `[PINCHTAB_PROFILE_ID], `[PINCHTAB_SERVER] e `[PINCHTAB_CONFIG] somente para a configuração e a evidência do cenário.
5. Inserir `[PINCHTAB_SESSION] apenas no ambiente do registro MCP local que aponta para o mesmo `[PINCHTAB_SERVER] e `[PINCHTAB_CONFIG]. Nunca colocar o valor em Markdown, log, comando versionado, resposta ao usuário ou arquivo rastreado pelo Git.
6. Recarregar o registro MCP e executar uma chamada inofensiva, como `[list_tabs]. Aceitar a credencial somente quando a chamada não retornar `[401 session_auth_required] nem `[401 bad_session].
7. Registrar no relatório apenas o identificador da sessão, o perfil, o endpoint e o caminho da configuração; ocultar o token.
8. Cada execução cria uma sessão nova e não revoga a anterior. Revogar manualmente pelo identificador as sessões que deixarem de ser usadas.

O arquivo `[.tools/pinchtab-debug/test-session.env] é ignorado pelo Git. Se o Run imprimir o token, gravá-lo fora desse arquivo ou apontar para outra instância, o agente deve registrar `[BLOCKED] e não continuar o cenário.

## Resultado e evidência

Um cenário recebe `PASS` somente quando a evidência demonstra que o MCP encaminhou as operações à instância iniciada por `C:\utc\dev\pinchtab\bin\windows-amd64\pinchtab.exe` do build registrado. Uma operação bem-sucedida em instância gerenciada pelo plugin prova apenas o plugin ou o MCP; ela nunca valida o build candidato.

O relatório deve registrar:

| Evidência | Valor obrigatório |
| --- | --- |
| Build | configuração `BUILD - All Platforms`, horário, exit code e artefato |
| Artefato | caminho absoluto, tamanho e SHA-256 |
| Processo servidor | PID, executável, linha de comando e horário de início |
| Configuração | caminho de `PINCHTAB_CONFIG`, diretório de estado e porta |
| MCP | namespace ou registro usado e endpoint configurado |
| Instância observada | `instanceId` retornado por `list_tabs` e correlação registrada |
| Cenário | passos, resultados esperados, resultados observados e evidências das respostas |
| Encerramento | PID revalidado, saída confirmada e porta liberada quando o cenário exigir parada |

Se qualquer identidade não puder ser comprovada, registrar `BLOCKED` e a evidência ausente. Não substituir essa prova por health check, título da aba, sucesso de navegação, posição da aba, PID memorizado ou relato anterior.

## Referências de documentação

A estrutura de objetivo, precondições, passos, resultados esperados, resultados observados e evidências usa [ISO/IEC/IEEE 29119-3](https://ieeexplore.ieee.org/document/9591577/) como referência de documentação, sem declarar conformidade integral. A organização de cenários Markdown dirigidos por agente considera as convenções dos [Playwright Test Agents](https://playwright.dev/docs/test-agents) como referência de implementação, sem tratá-las como padrão universal.
