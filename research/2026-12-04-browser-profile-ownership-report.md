# Exclusividade de perfis Chromium

Data: 2026-12-04. Código: cd31f274831d5cdc363157ac947bcf3d1d4a262b. Escopo: pesquisa e comparação estática, sem testes unitários locais nem alteração da aplicação.

## Conclusão

A arquitetura central é adequada para instâncias cooperantes do PinchTab: reserva anterior ao lançamento, propriedade explícita, fechamento gracioso e preservação quando não se confirma saída. Não há fundamento para chamar a implementação inteira de melhor solução: existem lacunas na completude da descoberta, identidade dos processos e coordenação com lançadores externos.

## Fontes verificadas

- [Chromium: User Data Directory](<https://chromium.googlesource.com/chromium/src/+/main/docs/user_data_dir.md>): documento extraído sem truncamento. Duas instâncias não compartilham o mesmo diretório de dados; subperfil não é sinônimo desse diretório.
- [Chromium: ProcessSingleton POSIX](<https://chromium.googlesource.com/chromium/src/+/main/chrome/browser/process_singleton_posix.cc>): comentário inicial lido, blob 827a8a94b0a185638678d63e3e8f9f5e380cca28. Segundo lançamento pode encaminhar argumentos ao primeiro; certas situações sem resposta permitem encerrá-lo. Não houve leitura integral de todas as plataformas.
- [Playwright: launchPersistentContext](<https://playwright.dev/docs/api/class-browsertype#browser-type-launch-persistent-context>): seção e userDataDir lidos. Exige diretórios distintos para instâncias simultâneas e recomenda perfil dedicado. É referência de implementação, não norma universal.
- [Linux: flock(2)](<https://man7.org/linux/man-pages/man2/flock.2.html>): página extraída sem truncamento. Exclusividade cooperativa, modo não bloqueante, identidade do arquivo aberto e liberação ao fechar descritores. Sistemas de arquivos remotos têm particularidades.
- [Microsoft: LockFileEx](<https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-lockfileex>): parâmetros e Remarks lidos. Exclusividade, falha imediata e liberação no fechamento ou término. Recomenda desbloqueio explícito; fechar o handle não é declarado incorreto.
- [chromedp: Cancel](<https://pkg.go.dev/github.com/chromedp/chromedp#Cancel>): seção lida integralmente. Fechamento gracioso quando o contexto alocou o navegador, espera pelos recursos e timeout. Não estende essa garantia a qualquer contexto anexado.
- [Linux: pidfd_send_signal(2)](<https://man7.org/linux/man-pages/man2/pidfd_send_signal.2.html>): página extraída sem truncamento e Notes relida. Documenta reutilização de PID e referência estável ao processo.
- [gopsutil v4.26.11](<https://github.com/shirou/gopsutil/blob/v4.26.11/process/process_linux.go>): leitura dirigida de NameWithContext, CmdlineSliceWithContext e ProcessesWithContext. A enumeração Linux ignora erros individuais de NewProcessWithContext. Outros backends não foram integralmente revisados.

Consulta Google executada: Chromium user data directory two instances ProcessSingleton lock. Síntese gerada pelo buscador não foi usada como evidência. Demais fontes abertas diretamente no navegador autorizado.

## Comparação com a implementação

### Fundamentos adequados

[profile_lease.go](<../internal/bridge/profile_lease.go>) resolve o caminho e mantém um arquivo lateral estável, sem removê-lo ao liberar. [profile_lease_unix.go](<../internal/bridge/profile_lease_unix.go>) usa flock exclusivo não bloqueante; [profile_lease_windows.go](<../internal/bridge/profile_lease_windows.go>) usa LockFileEx equivalente. Preservar o arquivo evita trocar sua identidade entre concorrentes, por inferência das semânticas documentadas.

[bridge_lifecycle.go](<../internal/bridge/bridge_lifecycle.go>) reserva antes de iniciar, separa navegador anexado e condiciona limpeza a profileLease e ownedBrowserStarted. Para perfil persistente, tenta chromedp.Cancel e confirma saída antes de remover arquivos. Recusar duplicidade antes de lançar é coerente com preservar o navegador original: ProcessSingleton pode encaminhar a segunda invocação ao primeiro. O lease adicional é decisão interna adequada, não exigência do Chromium.

### Lacuna: ausência versus inspeção incompleta

[profile_process.go](<../internal/bridge/profile_process.go>) ignora erro de proc.Name(), usa lista finita de nomes e compara caminhos limpos textualmente, sem resolver aliases do argumento observado. Propaga erro de CmdlineSlice apenas para nomes reconhecidos. A própria enumeração Linux da gopsutil pode omitir entradas.

[wait_for_exit.go](<../internal/bridge/wait_for_exit.go>) considera lista vazia sem erro uma saída confirmada; WithUnusedProfile permite manutenção nessa condição. Assim, preservar na incerteza não está garantido em toda a cadeia. Isso é evidência estática de uma lacuna, não prova da causa das falhas do CI. A solução precisa distinguir ausência confirmada de inspeção incompleta relevante, sem bloquear por qualquer processo comprovadamente alheio.

### Lacuna: PID sem identidade estável

[cleanup.go](<../internal/bridge/cleanup.go>) enumera PIDs e depois envia sinais; [cleanup_windows.go](<../internal/bridge/cleanup_windows.go>) chama taskkill com números enumerados. Comparar perfil não mantém identidade até a ação. A documentação de pidfd descreve essa janela de reutilização. Preferir referência ao processo criado, encerramento confirmado e adaptação nativa por plataforma; gopsutil é descoberta, não prova de propriedade. Não foi observada reutilização real nesta sessão.

### Limite: lançadores externos

Chrome externo não adquire o arquivo lateral do PinchTab. A verificação seguida de ação não é atômica contra esse participante. [profile_lock.go](<../internal/bridge/profile_lock.go>) consulta processos antes de remover Singleton; o lease adicional não torna essa remoção universalmente segura. Chromium também considera hostname e cookie, não apenas processo local. Limitar garantia a diretórios locais dedicados sob gestão exclusiva e preservar ProcessSingleton; não inferir segurança de perfil compartilhado entre hosts de uma varredura local. Não houve reprodução de concorrência externa.

## Coesão e SOLID

Separar reserva, descoberta e ciclo de vida é coerente. Adaptadores nativos pequenos e gopsutil centralizado reduzem duplicação. A principal deficiência é contratual: descoberta vazia pode representar cobertura incompleta, mas seus consumidores tratam como prova. A política de preservação precisa atravessar essa fronteira. Portabilidade de API não equivale a identidade estável. Não há justificativa para adicionar abstrações genéricas apenas para alegar SOLID.

## Testes e limitações

Cenários antigos sem propriedade registrada, sem ProfileDir, com expectativa de remover lock após permission denied e inventário antigo de exclusões conflitam com contratos alterados. Não justificam enfraquecer a proteção nem dispensar validação. A mudança anterior de listagem de abas é separada e não é fundamentada por estas fontes.

Não foram executados testes unitários locais, reproduzidas corridas, certificados todos os lançamentos, determinada a causa detalhada do E2E ou aprovada a release. A pesquisa não autoriza alterar a aplicação nem republicar v0.15.7.
