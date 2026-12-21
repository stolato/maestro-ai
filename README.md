<div align="center">

<img src="docs/icone.png" width="112" alt="">

# Maestro AI

**Converse com um PM e acompanhe os agentes do [Claude Code](https://code.claude.com) trabalhando no seu projeto.**

App para macOS · Go + [Wails](https://wails.io) · [Licença MIT](LICENSE)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/conversa-dark.png">
  <img src="docs/conversa-light.png" width="860" alt="Janela do Maestro: na lateral, o PM, dois agentes rodando e dois terminados; no centro, a conversa com o PM">
</picture>

</div>

Você fala só com o PM. Ele divide o trabalho entre os agentes do projeto (backend, mobile, web, UX…), e o Maestro mostra quem está rodando, quem terminou e quem precisa de você.

O app usa o Claude Code instalado no seu Mac, com o seu login e os agentes que você já tem em `.claude/agents`. Projeto independente, sem vínculo com a Anthropic.

## O que dá para fazer

### Acompanhar os agentes

- Abrir a thread de um agente, ver o que ele está fazendo e voltar ao PM com `Esc`.
- Parar um agente sem interromper os outros.
- Fechar o app sem parar quem está trabalhando. Ao voltar, um resumo mostra o que terminou e o que foi commitado.
- Receber notificação quando o PM responde ou precisa de você.

### Decidir passo a passo

As perguntas do PM viram múltipla escolha, com revisão antes de enviar. Pedidos de permissão aparecem no mesmo lugar.

<img src="docs/decisoes.png" width="760" alt="PM pedindo duas decisões, com opções de múltipla escolha e uma recomendada">

### Revisar o que mudou

Veja as mudanças não commitadas por pasta e leia os documentos `.md` do projeto. Cada item aberto do `BACKLOG.md` tem um botão para pedir ao PM.

<img src="docs/mudancas.png" width="760" alt="Mudanças não commitadas agrupadas por pasta, com o diff de um arquivo aberto">

### Controlar modelo e gasto

<img src="docs/ajustes.png" width="380" align="right" alt="Ajustes com o modelo e a parte do gasto do PM e de cada agente">

- Escolher o modelo do PM e de cada agente.
- Ver quanto cada um pesa no gasto da conversa. É uma estimativa pelos preços de tabela.
- Acompanhar o limite da sessão e da semana, com a hora em que resetam.
- Continuar sozinho quando o limite resetar, se você ligar a opção.
- Manter o Mac acordado só enquanto há trabalho.

<br clear="both">

### Montar uma equipe

Em um projeto sem agentes, o Maestro é um chat comum com o Claude. Ele pode analisar o projeto, dizer se vale a pena ter agentes e propor uma equipe para você escolher.

### Mandar prints e arquivos

Cole, arraste ou escolha arquivos de até 20 MB. O PM repassa o caminho ao agente que precisar ver.

## Instalar

Ainda não há versão pronta para baixar: é preciso compilar.

**Você precisa de**

- macOS
- [Claude Code](https://code.claude.com) instalado e logado
- Go 1.26 ou mais novo

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
git clone https://github.com/stolato/maestro-ai.git
cd maestro-ai
./build.sh
open build/bin/Maestro.app
```

Na primeira vez, escolha a pasta do projeto no canto superior esquerdo.

**Notificações:** o macOS só as libera para apps assinados. O `build.sh` usa o seu certificado "Apple Development", se houver. Sem ele, o resto do app funciona normalmente.

## Atalhos

| Tecla | Ação |
|---|---|
| `⌘1` | Ir para o PM |
| `⌘2` a `⌘9` | Ir para um agente |
| `⌘N` | Nova conversa |
| `Esc` | Voltar ao PM |
| `Shift+Enter` | Quebrar linha na mensagem |

## Antes de usar

- **O PM age sem perguntar em boa parte dos casos.** Ele roda no modo de permissão `auto` do Claude Code. Para mudar, edite `--permission-mode` em `internal/app/process.go`.
- **Uma atualização do Claude Code pode quebrar algo.** O app lê as conversas em `~/.claude/projects`, que é um formato interno.
- **O app em si só altera a linha `model:` dos agentes**, quando você escolhe um modelo. O resto quem altera são o PM e os agentes.
- **Uma conversa aberta no terminal ou na IDE fica só para leitura** no Maestro até você fechá-la lá.

## Desenvolver

```sh
go test ./...
CLAUDE_AGENTS_DIR=/tmp/maestro-dev wails dev
```

`CLAUDE_AGENTS_DIR` separa os dados de teste dos do app de verdade. O `wails dev` grava por cima de `build/bin/Maestro.app`, então rode `./build.sh` ao terminar.

| Pasta | O que tem |
|---|---|
| `main.go` | Entrada do app |
| `internal/app` | A janela, os processos do PM, permissões, anexos, mudanças e ajustes |
| `internal/claude` | Leitura das conversas do Claude Code e cálculo do gasto |
| `frontend/dist` | Interface em HTML, CSS e JavaScript puros, sem npm |
| `build` | Ícone e configuração do pacote para macOS |
| `docs` | Imagens deste README |

A versão fica em `info.productVersion`, no `wails.json`.

## Licença

[MIT](LICENSE). Os prints usam um projeto fictício.
