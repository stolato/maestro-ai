# Backlog

- [ ] **Decidir pelo celular com um bot do Telegram:** receber no Telegram as perguntas e os pedidos de permissão e responder por botões, com o PC ligado e o app aberto. Os detalhes estão no `BACKLOG.md`.
  - Primeira versão: perguntas de múltipla escolha, permitir ou negar, e o aviso de que o PM respondeu.
  - Pontos de encaixe: `notifyRequest` (`internal/app/notify.go`) avisa e `Answer` (`internal/app/process.go`) responde.
  - O PC consulta o Telegram, então não precisa de servidor nem de porta aberta.
  - Segurança: aceitar só o chat do usuário e mostrar o comando completo ao pedir permissão, nunca cortado.
  - Avisar quando o pedido já foi respondido no PC. Hoje `Answer` ignora a segunda resposta sem dizer nada.
  - Limite: as perguntas passam pelos servidores do Telegram, sem criptografia de ponta a ponta.
  - Antes de começar: testar se o Remote Control do Claude Code funciona com as sessões que o app abre (`claude -p` com stream-json). Se funcionar, talvez o bot não seja necessário.
  - Fora da primeira versão: mensagens livres, histórico e diffs. Um app próprio só se o bot for usado todo dia.
- [ ] **Resultado do CI depois do push:** mostrar na tela de Mudanças se passou ou falhou, com um botão para mandar o erro ao PM.
  - Precisa funcionar em GitHub, GitLab e Bitbucket, não só no GitHub Actions.
  - Definir antes como entrar na conta de cada um: repositórios privados exigem login ou token.
