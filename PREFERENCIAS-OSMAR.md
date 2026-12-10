# Preferências recorrentes do Osmar para trabalhos no PinchTab

Este arquivo registra somente preferências estáveis e repetidas. Instruções explícitas da tarefa atual prevalecem. Este arquivo não autoriza efeitos externos nem ampliação de escopo.

## Arquitetura e nomes

- Aplicar design orientado ao domínio e os princípios SOLID desde a arquitetura, sem criar camadas ou abstrações vazias.
- Separar responsabilidades do domínio, autorização, persistência, transporte e integração quando essas responsabilidades existirem.
- Dar a módulos, tipos, funções, interfaces e arquivos nomes que revelem sua responsabilidade e o conceito representado.

## Mudança e escopo

- Fazer a menor mudança que resolva o objetivo completo.
- Manter escopo estrito: não adicionar integrações, dependências, refatorações, inicialização ou melhorias não solicitadas.
- Inspecionar o estado atual antes de editar e preservar trabalho, dados e configuração não relacionados.

## Testes e validação funcional

- Não criar testes unitários.
- Validar funcionalmente no sistema real, com os componentes e controles usados pelo usuário.
- Não considerar build, health check, mock, alteração parcial ou relato de agente como conclusão.
- Instalar o artefato local no componente ativo, confirmar que ele está em uso e concluir o fluxo real de ponta a ponta.
- Repetir os cenários relevantes quando a mudança afetar ciclo de vida, recuperação, concorrência, conexão, persistência ou propriedade de recursos.

## Plano e comunicação

- Manter o plano curto, legível e executável, separado do histórico e das evidências já produzidas.
- Não usar abreviaturas opacas.
- Comunicar fatos comprovados, incertezas e autorizações necessárias sem jargão de processo.

## Continuidade e coordenação

- Continuar autonomamente até a conclusão enquanto existir uma próxima ação autorizada e recuperável.
- Parar somente diante de bloqueio real, informação indispensável do usuário ou autorização externa obrigatória.
- O agente principal sempre coordena e revisa; todo trabalho executável é delegado; cada subagente recebe um nome sugestivo conforme o papel, como `perguntador1`, `pesquisador1`, `implementador1` e `revisor1`.

## Ferramentas do projeto

- Usar IntelliJ e Serena por meio de servidores de Protocolo de Contexto de Modelo para leitura, navegação, alteração, build, execução e verificação do projeto.
- Preferir operações estruturadas e semânticas adequadas à operação.
- Iniciar o aplicativo para testes exclusivamente pelas configurações Run do IntelliJ vinculadas ao projeto PinchTab.
- Reutilizar a configuração Run existente adequada à inicialização do aplicativo para testes.
- Nunca iniciar o aplicativo para testes pelo terminal do IntelliJ, terminal externo, shell/CLI do sistema operacional ou execução direta de processos fora dessas configurações Run.
- Quando a configuração Run necessária para iniciar o aplicativo para testes não existir, configurá-la pelo IntelliJ autorizado antes de iniciar.
- Quando faltar capacidade autorizada para configurar ou executar essa Run, interromper somente a inicialização afetada e informar a limitação, sem recorrer a outro canal.
- Esta regra limita a inicialização do aplicativo para testes; não altera as regras de Git, build, diagnóstico, leitura, edição e interações autorizadas pelo navegador.
- Para executar o PinchTab, usar exclusivamente o binário padrão produzido pela configuração IntelliJ `BUILD - All Platforms`: no Windows AMD64, `C:\utc\dev\pinchtab\bin\windows-amd64\pinchtab.exe`.
- Iniciar esse próprio `pinchtab.exe` por uma configuração Run do IntelliJ vinculada ao projeto PinchTab, com `PINCHTAB_CONFIG` apontando para a configuração isolada necessária e os argumentos do servidor; confirmar pelo PID e pelo caminho do executável que o processo em uso é exatamente o arquivo da saída.
- Na validação pelos MCPs do PinchTab, comprovar antes da operação que o endpoint MCP está conectado à instância iniciada pelo binário gerado. Registrar o identificador da instância retornado pelo MCP e correlacioná-lo com o processo, porta, configuração e caminho `C:\utc\dev\pinchtab\bin\windows-amd64\pinchtab.exe`.
- Uma operação MCP executada por uma instância gerenciada pelo plugin ou por qualquer instância sem essa correlação não valida o binário gerado. Relatar essa operação apenas como validação do plugin ou do MCP, nunca como validação do build.
- Executar o fluxo real pelo MCP somente depois dessa comprovação e registrar a instância usada, a operação, o resultado e a evidência de que o binário gerado processou a solicitação.
- Não executar o temporário criado por `APPLICATION - PinchTab`, binário candidato criado por comando de build avulso nem binário de caminho alternativo.

## Invariantes do PinchTab

- PinchTab é o gateway entre o plugin e o navegador.
- O plugin nunca envia comandos diretamente ao Chromium.
- O perfil é entidade e configuração do cliente PinchTab; o navegador usado internamente é detalhe de implementação e não participa do contrato de autorização.
- A propriedade de cada aba pertence à identidade completa `(installationId, sessionId, agentId)`. Compartilhar estado do perfil escolhido pelo cliente, cookies ou login não transfere essa propriedade; outro `sessionId`, mesmo com o mesmo `agentId`, não herda abas.
- Toda mudança executável deve terminar com o artefato local instalado e validado em uso real.

## Efeitos externos

- Push, merge, release, publicação, implantação remota, exclusão de dados, alteração de infraestrutura compartilhada, gasto financeiro e ampliação de acesso exigem autorização explícita separada.
