# Claude Switcher

Um app pequeno de barra de menus para Mac que deixa você usar **mais de uma conta do Claude no mesmo Mac**, uma de cada vez, sem trocar de usuário do macOS, sem linha de comando e sem instalar outro cliente.

Ele mostra suas contas como o seletor do próprio Claude (foto, nome e plano). Você clica numa conta e o app do Claude fecha e abre de novo já nela. Conversas, projetos e configurações de cada conta nunca se misturam.

![Trocando da conta pessoal para a do trabalho pela barra de menus](docs/demo.gif)

> Projeto independente, sem relação com a Anthropic. "Claude" é marca da Anthropic.

## O que faz

- **Trocar de conta:** fecha o Claude da conta atual e abre o da conta escolhida. O comando `claude` do Terminal passa a usar a mesma conta.
- **Adicionar conta:** abre um Claude vazio, na tela de login. Você entra pelo próprio Claude e a conta aparece na lista com foto, nome e plano.
- **Apagar conta:** fecha o Claude dela, sai da conta e manda as pastas dela para o Lixo.

## Requisitos

- macOS 14 ou mais novo, Mac com Apple Silicon
- O app [Claude para Mac](https://claude.ai/download)
- Xcode ou as Command Line Tools (`xcode-select --install`), para compilar

## Instalar

```bash
git clone https://github.com/rafaelcesartec/claude-switcher.git
cd claude-switcher
./build.sh --install
```

O app vai para `~/Applications` e aparece na barra de menus. Para ele abrir junto com o Mac, adicione-o em **Ajustes do Sistema → Geral → Itens de início**.

## Como funciona

- A primeira conta é a que o Claude já usa, nas pastas normais dele.
- Cada conta nova ganha pastas próprias em `~/.claude-contas/conta-N/`: `app` para o app do Claude (`--user-data-dir`) e `code` para o Claude Code (`CLAUDE_CONFIG_DIR`).
- A lista de contas fica em `~/.config/claude-contas/`.
- Para o comando `claude` seguir a conta escolhida, o app adiciona um bloco curto ao `~/.zshrc`, entre as linhas `# >>> alternador-de-contas >>>` e `# <<< alternador-de-contas <<<`. Para tirar, apague esse bloco.
- Foto, nome e plano são lidos dos arquivos que o próprio Claude grava no seu Mac. O app nunca lê senhas nem tokens de login, e não envia nada para a internet.

## Limitações

- Funciona só com o `zsh`, o shell padrão do macOS.
- A foto, o nome e o plano vêm de arquivos internos do Claude. Se o Claude mudar o formato deles, a conta pode aparecer só com a inicial e "Conta do Claude" até o app ser atualizado.
- Numa conta adicionada pelo app, o comando `claude` do Terminal pede login na primeira vez. A aba Code dentro do app funciona normalmente.

## Licença

[MIT](LICENSE)
