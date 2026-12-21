# Maestro AI

App de macOS para acompanhar um projeto do [Claude Code](https://code.claude.com) em que você conversa com um PM e ele delega para outros agentes (backend, mobile, web, UX…).

Projeto independente, sem vínculo com a Anthropic.

## O que faz

- Conversa com o PM e mostra quais agentes estão rodando, terminaram ou precisam de você. Dá para abrir a thread de cada um e parar um deles.
- Em projeto sem agentes, vira um chat com o Claude, que pode analisar o projeto e propor uma equipe.
- Decisões em passo a passo de múltipla escolha, pedidos de permissão e notificações.
- Anexos por colar, arrastar ou escolher. O PM repassa o caminho do arquivo aos agentes.
- Documentos `.md` do projeto, mudanças não commitadas e botão "Pedir ao PM" nos itens do `BACKLOG.md`.
- Uso do plano, contexto da conversa, gasto por agente e modelo de cada um.
- Fechar o app não interrompe quem está trabalhando.

## Requisitos

- macOS, com o Claude Code instalado e logado
- Go 1.26 ou mais novo e [Wails v2](https://wails.io)
- Um projeto, de preferência em git. Os agentes ficam em `.claude/agents/*.md`
- Opcional: certificado "Apple Development", sem o qual o macOS recusa as notificações

## Compilar

```sh
./build.sh                       # gera e assina build/bin/Maestro.app
go test ./...
```

A versão fica em `info.productVersion`, no `wails.json`, e aparece em Ajustes.

Para desenvolver com o app de verdade aberto, use outra pasta de dados:

```sh
CLAUDE_AGENTS_DIR=/tmp/maestro-dev wails dev
```

## Bom saber

- O PM roda em modo de permissão `auto`: boa parte das ações acontece sem perguntar. Mude em `process.go`.
- O app lê as conversas em `~/.claude/projects`, um formato interno do Claude Code que pode mudar em uma atualização.
- No projeto, ele só escreve a linha `model:` dos agentes, quando você escolhe um modelo em Ajustes.

## Licença

[MIT](LICENSE)
