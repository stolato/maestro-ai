<div align="center">

<img src="docs/icone.png" width="112" alt="">

# Maestro AI

[English](README.md) · **Português**

**Converse com um PM e acompanhe os agentes do [Claude Code](https://code.claude.com) trabalhando no seu projeto.**

App para macOS e Linux · Go + [Wails](https://wails.io) · [Licença MIT](LICENSE)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/conversa-dark.png">
  <img src="docs/conversa-light.png" width="860" alt="Janela do Maestro: na lateral, as pendências, o PM, dois agentes rodando, as mudanças e os documentos; no centro, a conversa com o PM, com links para os arquivos citados e uma mensagem na fila">
</picture>

</div>

Você fala só com o PM. Ele divide o trabalho entre os agentes do projeto (backend, mobile, web, UX…), e o Maestro mostra quem está rodando, quem terminou e quem precisa de você.

O app usa o Claude Code instalado no seu computador, com o seu login e os agentes que você já tem em `.claude/agents`. Projeto independente, sem vínculo com a Anthropic.

## O que dá para fazer

Os atalhos abaixo são os do macOS. No Linux, use `Ctrl` no lugar de `⌘`.

### Acompanhar os agentes

- Abrir a thread de um agente, ver o que ele está fazendo e voltar ao PM com `Esc`.
- Parar um agente sem interromper os outros.
- Fechar a janela sem parar quem está trabalhando: o app fica no Dock, como o Mail. Ao voltar, um resumo mostra o que terminou e o que foi commitado.
- Receber notificação quando o PM responde ou precisa de você.
- Pôr mensagens na fila com `⌘Enter`: cada uma vai quando o trabalho atual termina. A fila pausa se houver erro, interrupção ou pergunta.
- Saber se o PM já leu o que você mandou no meio do trabalho: a mensagem fica marcada como aguardando até ele receber.
- Copiar uma resposta inteira ou só um bloco de código.
- Ver no ícone do Dock quantos estão trabalhando, ou um **!** quando alguém espera você.

### Trabalhar em vários projetos

Troque de projeto pelo menu no nome dele, e os agentes do anterior continuam. O menu mostra onde alguém trabalha, terminou ou precisa de você, e a notificação leva direto à conversa.

- **Pendências** (`⌘I`) junta as decisões e respostas que esperam por você em todos os projetos, para responder num lugar só.
- **Trocar de conversa** pelo nome dela, na lateral: a lista tem busca, data e o que está trabalhando ou esperando você.
- **Ir para** (`⌘K`) abre um projeto, conversa, agente, documento ou arquivo.
- **Abrir arquivo pelo nome** (`⌘P`) procura só no nome do arquivo. Com uma `/`, também na pasta.
- **Buscar** (`⇧⌘F`) procura o que foi dito nas conversas de todos os projetos e abre na mensagem.

<img src="docs/pendencias.png" width="760" alt="Pendências de dois projetos: uma decisão de múltipla escolha em um e uma resposta do PM no outro, com campo para responder">

### Trabalhar em paralelo no mesmo projeto

Ao lado do botão de nova conversa, **Nova tarefa em paralelo** pede só o que deve ser feito. O app dá o nome, cria uma pasta e uma branch só para ela (um *worktree* do git) e o PM começa, em uma conversa própria. Ninguém mexe nos arquivos do outro.

<img src="docs/tarefas.png" width="760" alt="Projeto com três tarefas em paralelo na lateral: uma terminou, outra trabalha e outra espera uma decisão. Acima da caixa de mensagem, a barra diz que o trabalho está só na tarefa, com o botão Concluir">

- As tarefas aparecem na lateral, com o que cada uma está fazendo. Um clique troca de uma para outra.
- A tarefa parte do último commit da branch atual. O `.env` só é copiado se você marcar.
- Um comando seu, como `npm install`, pode preparar cada tarefa nova. Você escolhe em **Ajustes → Automação**.
- Uma barra na conversa diz onde está o trabalho: só na tarefa, ou já no projeto. **Concluir…** faz o commit, com a mensagem sugerida, e junta na branch do projeto, só no seu computador. Se houver conflito, nada muda no projeto, e um botão pede ao PM para resolver dentro da tarefa. Se preferir, envie a branch e abra o pull request.
- Encerrar apaga a pasta, mas só se não houver nada por commitar, salvar, responder ou na fila. A branch fica se tiver commits que o projeto ainda não tem.

<img src="docs/concluir.png" width="460" alt="Janela para concluir a tarefa: os arquivos que mudaram, a mensagem do commit já sugerida e o botão para commitar e juntar em main">

### Decidir passo a passo

As perguntas do PM viram múltipla escolha, com revisão antes de enviar. Pedidos de permissão aparecem no mesmo lugar.

<img src="docs/decisoes.png" width="760" alt="PM pedindo duas decisões, com opções de múltipla escolha e uma recomendada">

### Git: revisar, commitar e ver o histórico

Veja as mudanças não commitadas por pasta, com o código colorido como em um editor. O commit fica sempre à mão, embaixo dos arquivos.

- Comentar as linhas do diff clicando no número, e enviar todos os comentários de uma vez ao PM.
- Rodar um comando seu, como os testes, quando uma resposta termina e algo mudou. O resultado aparece nas mudanças e na notificação, e um botão manda o erro ao PM.
- Commitar só os arquivos que você marcar, com uma mensagem sua ou sugerida pelo Haiku.
- Ver a branch no topo de qualquer tela e, dali mesmo, trocar para outra, daqui ou do remoto, ou criar uma, sem perder o que não foi commitado.
- Receber os commits novos do remoto (pull), só quando dá para avançar sem merge e sem ninguém trabalhando no projeto. Se os dois lados mudaram, um botão pede ao PM para juntar.
- Enviar os commits para o GitHub ou outro remoto (push, nunca forçado) e abrir a página do pull request no navegador.
- Ver o **histórico** como uma árvore de commits, de todas as branches ou só da atual, com o que ainda não foi enviado marcado. Clique em um commit para ver a mensagem, os arquivos e o diff de cada um, ou para perguntar ao PM sobre ele.
- Em um commit, criar uma branch a partir dele, copiar o código, abrir no site ou desfazê-lo com um commit novo (revert). Se der conflito, tudo volta como estava. O app não faz reset, rebase nem push forçado.
- Buscar commits por mensagem, autor ou código, e ver só os de um arquivo, pelo **⋯** no topo dele.
- Arquivos que costumam ter senhas e chaves (`.env`, `.pem`, `id_rsa`…) aparecem na lista, mas sem o conteúdo, que também não vai para a sugestão de mensagem.
- Descartar as mudanças de um arquivo. Uma cópia fica na pasta `discarded`, junto dos ajustes do app.

<img src="docs/mudancas.png" width="760" alt="Página do Git: a verificação que passou, os commits para enviar, o diff de um arquivo com um comentário em uma linha e, embaixo, a mensagem do commit">

<img src="docs/historico.png" width="760" alt="Histórico do projeto: a árvore de commits com as branches, uma tag, os autores, as datas e os commits ainda não enviados">

### Ler e editar os arquivos do projeto

Leia qualquer arquivo e faça mudanças rápidas sem abrir uma IDE. O que o git ignora e arquivos de senhas e chaves não aparecem, menos os `.env`, que ficam com o conteúdo escondido até você pedir.

- Clicar no caminho que o agente citou: `run.go:42` abre na linha.
- Editar ao abrir, com cores, recuo automático, busca e troca (⌘F) e vários cursores. ⌘S salva. As palavras do próprio arquivo aparecem como sugestão, e **Tab** aceita.
- Abrir vários arquivos, cada um em sua aba. As abas voltam quando você abre o app de novo. O botão direito em uma aba fecha ela, as outras ou todas.
- Não perder o que não foi salvo, mesmo se o app fechar. O texto fica junto dos ajustes do app, menos o de um `.env`, que nunca é copiado: antes de sair com um deles por salvar, o app pergunta.
- Comparar as duas versões lado a lado quando um agente muda o arquivo que você está editando, e escolher o que fica.
- Ver, ao lado do número da linha, o que mudou desde o último commit.
- Buscar um texto em todos os arquivos (`⌥⌘F`). Dos `.env`, só aparece o nome da variável.
- Formatar ao salvar, com o Prettier do projeto ou o `gofmt`. Você liga em cada projeto, em **Ajustes → Editor**, porque o Prettier pode rodar código dele.
- Abrir o arquivo na sua IDE, na mesma linha, pelo **⋯** no topo.
- Criar, renomear, mover e apagar arquivos e pastas, pelo **⋯** ou pelo botão direito. O que é apagado vai para a pasta `discarded`.
- Abrir a árvore **Arquivos**, com um ícone por tipo e uma marca nos alterados.
- Ler os documentos `.md` já formatados. Cada item aberto do `BACKLOG.md` tem um botão para pedir ao PM.
- Ver quem mudou cada linha, em qual commit e quando: no fim da linha do cursor ou, pelo **⋯**, em uma coluna do arquivo inteiro. Pare o mouse, ou use `⌥⌘B`, para ver a mensagem completa e perguntar ao PM por que mudou. Um clique abre o commit.
- Perguntar ao PM sobre o arquivo aberto, ou só sobre as linhas selecionadas.
- Ampliar imagens com um clique, a roda do mouse ou o trackpad.
- Deixar as listas de documentos e arquivos à esquerda ou à direita.

<img src="docs/arquivos.png" width="760" alt="Dois arquivos abertos em abas: ao lado do código, quem mudou cada linha e quando, e as linhas ainda não commitadas; à direita, os documentos e a árvore de arquivos">

### Controlar modelo e gasto

<img src="docs/ajustes.png" width="460" align="right" alt="Ajustes divididos em seções, com o modelo e a parte do gasto de cada agente do projeto">

- Escolher o modelo do PM e de cada agente, nos **Ajustes**, que separam o que vale para todos os projetos do que vale só para o aberto.
- Ver quanto cada um pesa no gasto da conversa. É uma estimativa pelos preços de tabela.
- Acompanhar o limite da sessão e da semana, com a hora em que resetam.
- Continuar sozinho quando o limite resetar, se você ligar a opção.
- Manter o computador acordado, e no Mac também a tela ligada, só enquanto há trabalho.
- Escolher o idioma (português ou inglês), o tema (claro, escuro ou igual ao sistema) e o tamanho do texto da conversa.

<br clear="both">

### Montar uma equipe

Em um projeto sem agentes, o Maestro é um chat comum com o Claude. Ele pode analisar o projeto, dizer se vale a pena ter agentes e propor uma equipe para você escolher.

Também dá para partir de um objetivo. Em **Montar uma equipe** (⌘K ou Ajustes), escreva por exemplo "fazer o lançamento deste projeto": o Claude procura skills no catálogo e propõe os agentes. Só o que você escolher é criado e instalado, e só neste projeto.

### Instalar skills

Em **Skills**, na lateral, procure no catálogo do Claude Code, filtre por loja e instale, atualize ou remova. O que você instala vale para todos os projetos. Em **Lojas** dá para adicionar um repositório do GitHub com outras skills.

As skills vêm dentro de plugins, que também podem trazer agentes, servidores MCP e comandos que rodam no seu computador. O Maestro mostra de onde vem o código e pergunta antes de instalar.

### Reusar prompts e comandos

Salve o que você pede sempre em **Prompts**, para todos os projetos ou só um. Depois digite `/` e o nome na mensagem: o texto entra na caixa e você pode mudar antes de enviar.

O `/` também lista os comandos e as skills do Claude Code, como `/compact`, `/context` e `/code-review`, e a resposta deles aparece na conversa. `/skills` mostra a lista inteira e `/clear` abre uma conversa nova.

<img src="docs/comandos.png" width="760" alt="Lista aberta ao digitar barra na mensagem: os prompts salvos e, abaixo, os comandos do Claude Code">

### Mandar prints e arquivos

Cole um print com `⌘V`, ou cole, arraste ou escolha arquivos de até 20 MB. Arquivos copiados no Finder também colam. O PM repassa o caminho ao agente que precisar ver.

## Instalar

Você precisa de uma conta do Claude (Pro, Max ou Console).

### macOS

Precisa do macOS 12 ou mais novo.

1. Baixe o DMG da [última versão](https://github.com/stolato/maestro-ai/releases/latest). Serve para Macs Intel e Apple Silicon.
2. Arraste o Maestro para a pasta Aplicativos e abra de lá.
3. O macOS vai bloquear na primeira vez, porque o app não tem assinatura paga da Apple. Vá em **Ajustes do Sistema → Privacidade e Segurança** e clique em **Abrir Mesmo Assim**.
4. A tela de boas-vindas instala o [Claude Code](https://code.claude.com) com o instalador oficial, se ainda não tiver, abre o login e pede a pasta do projeto.

<img src="docs/boas-vindas.png" width="560" alt="Tela de boas-vindas em três passos: Claude Code instalado, entrar na conta e escolher o projeto">

**Atualizações:** a versão instalada aparece em **Maestro → About Maestro** e nos Ajustes. O app consulta o GitHub ao abrir e a cada 6 horas. Quando sai uma versão nova, aparece o botão **Atualizar**. Ele troca o app e reabre, sem interromper quem está trabalhando.

**Notificações:** o macOS só as libera para apps assinados com um certificado. A versão do DMG não tem, então para recebê-las é preciso compilar em um Mac com certificado "Apple Development".

### Linux

Precisa do WebKitGTK 4.1: `webkit2gtk-4.1` no Arch, `libwebkit2gtk-4.1-0` no Debian e no Ubuntu 22.04 ou mais novo.

1. Baixe o `Maestro-…-linux-amd64.tar.gz` da [última versão](https://github.com/stolato/maestro-ai/releases/latest).
2. Extraia e rode `maestro/install.sh`. Ele instala só para o seu usuário, sem root: o programa em `~/.local/bin` e o atalho no menu de aplicativos.
3. A tela de boas-vindas segue como no macOS. O login abre no seu terminal.

Diferenças do macOS:

- **Fechar a janela fecha o app.** Os PMs e os agentes continuam trabalhando e aparecem de novo quando você abre o Maestro. Abrir o app outra vez com ele já aberto só traz a janela para a frente.
- **Quem está trabalhando aparece no título da janela**, por exemplo `Maestro (2)` ou `Maestro (!)`, em vez do ícone do Dock.
- **Colar prints e arquivos copiados** usa o `wl-paste` (pacote `wl-clipboard`) no Wayland ou o `xclip` no X11.
- **Manter acordado** usa o `systemd-inhibit`: o computador não suspende sozinho enquanto há trabalho, mas fechar a tampa ainda suspende.
- **Atualizar** baixa a versão nova, instala no lugar e reabre o app, como no macOS. Se o programa estiver em uma pasta do sistema, abre a página da versão.
- Os atalhos usam `Ctrl` no lugar de `⌘`.

### Compilar

Com Go 1.26 ou mais novo. No macOS:

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
git clone https://github.com/stolato/maestro-ai.git
cd maestro-ai
./build.sh
open build/bin/Maestro.app
```

O `build.sh` assina com o seu certificado, se houver. As atualizações pelo app mantêm essa assinatura.

No Linux não precisa do CLI do Wails, só do GTK 3 e do WebKitGTK 4.1 com os headers (`gtk3 webkit2gtk-4.1` no Arch, `libgtk-3-dev libwebkit2gtk-4.1-dev` no Debian e no Ubuntu):

```sh
./build.sh
./build/bin/maestro
```

## Atalhos

No Linux, use `Ctrl` no lugar de `⌘`.

| Tecla | Ação |
|---|---|
| `⌘1` | Ir para o PM |
| `⌘2` a `⌘9` | Ir para um agente |
| `⌘N` | Nova conversa |
| `⌥⌘F` | Buscar nos arquivos do projeto |
| `⌃Tab` | Ir para a próxima aba |
| `⌘P` | Abrir um arquivo pelo nome |
| `⌥⌘B` | Ver quem mudou a linha do cursor |
| `⌘K` | Ir para um projeto, conversa, agente, documento ou arquivo |
| `⌘I` | Pendências de todos os projetos |
| `⌘F` | Buscar na conversa |
| `⇧⌘F` | Buscar nas conversas de todos os projetos |
| `⌘,` | Ajustes |
| `⌘W` | Fechar a aba do arquivo na tela. Sem arquivo na tela, esconder a janela: os agentes continuam, e o ícone do Dock a traz de volta (só no macOS) |
| `⌘Q` | Fechar o app |
| `Esc` | Voltar ao PM |
| `⌘Enter` | Pôr a mensagem na fila, enquanto há trabalho |
| `Shift+Enter` | Quebrar linha na mensagem |

## Antes de usar

- **O PM age sem perguntar em boa parte dos casos.** Ele roda no modo de permissão `auto` do Claude Code. Para ele perguntar mais, mude em **Ajustes → Geral**.
- **Uma atualização do Claude Code pode quebrar algo.** O app lê as conversas em `~/.claude/projects`, que é um formato interno.
- **O app em si só altera o projeto quando você pede:** a linha `model:` dos agentes, ao escolher um modelo, e o que você commitar ou descartar nas mudanças. O resto quem altera são o PM e os agentes.
- **Uma conversa aberta no terminal ou na IDE fica só para leitura** no Maestro até você fechá-la lá.

## Desenvolver

```sh
go test ./...                    # no Linux: go test -tags webkit2_41 ./...
node frontend/test/ui.mjs        # a interface, com dados simulados; precisa do Chrome ou Chromium
CLAUDE_AGENTS_DIR=/tmp/maestro-dev wails dev
```

Antes de cada push, um pentest pode rodar sozinho. Ligue uma vez no seu clone:

```sh
git config core.hooksPath .githooks
```

Primeiro rodam os ataques já conhecidos, que são testes. Depois, se mudou algo além de textos, imagens, estilo e testes, o agente de `.claude/agents/pentest.md` lê o que vai ser enviado. Uma falha grave para o push. Sem internet ou sem limite de uso, o push segue com um aviso. O relatório fica em `.git/pentest.txt`, e `git push --no-verify` pula tudo uma vez.

Só para mudar o editor é preciso o npm. O resultado vai para o git, e o CI confere se está em dia:

```sh
cd frontend && npm ci --ignore-scripts && npm run check && npm run build
```

`CLAUDE_AGENTS_DIR` separa os dados de teste dos do app de verdade. O `wails dev` grava por cima de `build/bin/Maestro.app`, então rode `./build.sh` ao terminar.

| Pasta | O que tem |
|---|---|
| `main.go` | Entrada do app |
| `internal/app` | A janela, os processos do PM, permissões, anexos, mudanças e ajustes |
| `internal/claude` | Leitura das conversas do Claude Code e cálculo do gasto |
| `frontend/dist` | Interface em HTML, CSS e JavaScript puros. O `editor.js` é gerado |
| `frontend/src` | O editor de arquivos, em TypeScript, com o CodeMirror |
| `frontend/test` | Testes da interface: layout em vários tamanhos e as ações principais |
| `build` | Ícone; pacote e DMG do macOS em `darwin`, atalho, instalador e tar.gz do Linux em `linux` |
| `internal/lang` | O que o Go diz, em inglês |
| `docs` | Imagens do README |

A versão fica em `info.productVersion`, no `wails.json`.

### Traduzir

Os textos ficam em português no código e são a chave da tradução: `` tr`…` `` na interface, `lang.T` e `lang.Error` no Go. O inglês está em `frontend/dist/en.js` e `internal/lang/en.go`, e os testes falham se faltar um texto. Para um idioma novo, crie os dois arquivos e acrescente-o em `LANGUAGES` (`main.js`), em `languages` (`lang.go`), na lista de idiomas do `index.html` e em `CFBundleLocalizations`, nos dois `Info*.plist`. O editor tem os poucos textos dele em `frontend/src/editor.ts`.

### Publicar uma versão

Mude `info.productVersion` no `wails.json`, faça o commit e envie a tag com o mesmo número:

```sh
git tag v0.3.0
git push origin main v0.3.0
```

O GitHub Actions roda os testes, gera o DMG e publica em Releases.

## Licença

[MIT](LICENSE). Os prints usam um projeto fictício.
