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
