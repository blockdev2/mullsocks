# mullsocks

Cada programa escolhido sai por **um servidor SOCKS5 diferente da Mullvad**, por cima da Mullvad VPN já conectada.

```
Firefox Dev → 127.0.0.1:2081 ─┐                          ┌→ de-fra-wg-socks5-001 → IP alemão
Discord     → 127.0.0.1:2082 ─┤ mullsocks (sing-box) ─ túnel Mullvad ┤
curl/CLI    → 127.0.0.1:2083 ─┘                          └→ se-got-wg-socks5-004 → IP sueco
```

- **Não altera rotas, DNS nem firewall**, e não precisa de administrador. Só abre portas locais em 127.0.0.1, que a Mullvad permite.
- Não desconecta nem modifica a Mullvad: apenas lê `mullvad status`, `split-tunnel get` e `relay list`.
- Cada porta leva **somente** à saída do seu programa. Não existe rota "direta" de fallback, e a conexão ao SOCKS fica presa à interface `Mullvad`. Se a saída ou a VPN cair, o programa fica sem conexão; ele não troca de IP.

## Por que não "o PC inteiro"

A primeira versão usava uma TUN para capturar todo o tráfego. Os testes reais mostraram que o firewall WFP da Mullvad (subnível de peso máximo, *"Block all outbound connections"*) descarta qualquer tráfego que entra numa segunda interface. Contornar isso exigiria mexer no firewall da Mullvad. O modo por programa não exige.

## Instalação

Requer Windows 10/11, Mullvad VPN conectada e Go 1.26+ (só para compilar; o build precisa de `-ldflags=-checklinkname=0`, exigido pelo sing-box).

```powershell
.\build.ps1      # vet + testes + build → mullsocks.exe
```

## Uso

```powershell
mullsocks servers de-                                   # escolher saídas
mullsocks app add "C:\Program Files\Firefox Developer Edition\firefox.exe" --name firefox-dev --exit de-fra-wg-socks5-001
mullsocks app add "%LOCALAPPDATA%\Discord\app-*\Discord.exe" --name discord --exit se-got-wg-socks5-004
mullsocks app list
mullsocks launch firefox-dev      # sobe o motor se preciso, abre o programa e VERIFICA
mullsocks verify                  # verifica todos (ou: verify discord)
mullsocks status
mullsocks stop
```

- `--exit` aceita:
  - **um país** (`--exit jp`): no start é escolhido um servidor SOCKS daquele país que esteja respondendo. Até 6 são testados;
  - **uma cidade** (`--exit us-nyc`), com a mesma lógica;
  - **um servidor** específico (`de-fra-wg-socks5-001`), um hostname ou `IP:porta`;
  - nada, para usar `10.64.0.1`, o SOCKS do relay ao qual você está conectado.

  `mullsocks countries [filtro]` lista os 48 países e suas cidades. Programas diferentes no mesmo país tendem a cair em servidores, e portanto IPs, diferentes. O mesmo programa mantém o mesmo servidor entre reinícios enquanto ele estiver respondendo. O `status`, o `verify` e a TUI mostram o servidor escolhido (ex.: `jp (country) → jp-tyo-wg-socks5-203`).
- O caminho pode ter um `*`. O Discord muda de pasta a cada atualização, e o `*` escolhe a versão mais nova.
- Alterou programas com o motor rodando? Rode `mullsocks restart`. O `verify` e o `status` avisam quando isso é necessário.

### Métodos (`--method`, padrão `auto`)

| método | como o proxy é aplicado | detectado quando |
|---|---|---|
| `firefox` | perfil dedicado com `user.js`: SOCKS5, DNS remoto, sem fallback direto, sem DoH, sem QUIC, WebRTC só pelo proxy | `firefox.exe`, `librewolf.exe`, `waterfox.exe` |
| `chromium` | `--proxy-server=socks5://…`, `--host-resolver-rules` (nenhuma resolução local), `--disable-quic`, WebRTC sem UDP fora do proxy, **e** `NODE_USE_ENV_PROXY=1` + `HTTPS_PROXY`, porque o lado Node.js do Electron ignora `--proxy-server` (o processo principal do Discord saía direto sem isso, e o `verify` pegou) | há arquivos `*.pak` ao lado do exe (Chrome, Edge, Brave, Discord, Electron em geral) |
| `java` | `JAVA_TOOL_OPTIONS=-DsocksProxyHost=… -DsocksProxyPort=…` (todos os sockets da JVM) + variáveis do `env` | `java.exe`/`javaw.exe`, ou exe com JRE embutido (`jbr`, `jre`, `runtime`) — IDEs JetBrains, launchers Java |
| `env` | `ALL_PROXY=socks5h://…`, `HTTP(S)_PROXY`, `NODE_USE_ENV_PROXY=1` | qualquer outro (curl, git, Python, Go, Node, .NET…) |
| `none` | só reserva a porta; você configura o programa | Docker, apps com tela de proxy própria |

Navegadores Chromium (Chrome, Edge, Brave, Opera, Vivaldi…) também ganham um perfil dedicado (`--user-data-dir`). Assim eles funcionam com proxy **mesmo com o seu navegador normal aberto**, e o `verify` analisa só a instância com proxy, sem culpar o navegador normal. Apps Electron, como o Discord, mantêm a pasta de dados deles, então você não precisa entrar na conta de novo.

## Proxy do Windows (para o PC inteiro)

```powershell
mullsocks system on --exit de     # liga, saindo por qualquer servidor da Alemanha
mullsocks system exit us-nyc      # troca a região (o motor reinicia sozinho)
mullsocks system status
mullsocks system off              # devolve as suas configurações originais
```

Para adicionar um programa na TUI, `a` abre uma lista dos programas instalados (atalhos do menu Iniciar e da área de trabalho, apps da Store e ferramentas como git e curl), com busca, a opção **Browse for an .exe…** (abre o seletor de arquivos do Windows) e a de digitar o caminho.

Na TUI, use o botão **Windows: on/off** (`w`) e o botão **Change Region** (`c`). O estado aparece numa linha logo abaixo dos botões.

Ligado, o mullsocks aponta a configuração de proxy do Windows (Configurações → Rede e Internet → Proxy) para uma porta local própria (`127.0.0.1:2080`), com uma saída própria. Não precisa de administrador e não mexe no firewall da Mullvad. Endereços locais e de rede interna (`192.168.*`, `10.*`, `<local>`…) continuam diretos, para impressoras e roteador funcionarem.

**Quem segue o proxy do Windows** (testado: um programa .NET saiu por `de-fra-wg-socks5-003`): Edge, Chrome e navegadores Chromium no perfil normal, apps Electron, apps da Microsoft Store, programas .NET e muitos atualizadores. **Quem não segue:** o Firefox (usa configuração própria, a menos que esteja em "usar proxy do sistema"), jogos, apps nativos que abrem conexões diretas, UDP e serviços do Windows (WinHTTP).

Os programas cadastrados com `app add` continuam com a saída deles. O proxy do Windows serve como **saída padrão** para todo o resto que o segue.

## Cobertura de programas

O proxy por programa só alcança programas que **aceitam** configuração de proxy. A Mullvad bloqueia uma segunda interface de rede, então não dá para capturar o tráfego à força sem mexer no firewall dela.

| tipo de programa | exemplos | cobertura |
|---|---|---|
| Navegadores Firefox | Firefox, Developer, LibreWolf, Waterfox | ✅ completa (TCP + DNS; WebRTC só via proxy) |
| Navegadores Chromium | Chrome, Edge, Brave, Opera, Vivaldi | ✅ completa, com perfil dedicado |
| Electron / CEF | Discord, Slack, VS Code, Spotify, Signal, Obsidian | ✅ TCP + DNS, incluindo o processo Node principal |
| Java | IDEs JetBrains, Minecraft (Java), Burp | ✅ todos os sockets TCP da JVM |
| CLI e runtimes que leem variáveis | curl, git, Python, Go, Node, .NET, Rust (reqwest) | ✅ quando a biblioteca respeita `HTTP(S)_PROXY`/`ALL_PROXY` |
| Apps com configuração de proxy própria | Telegram, qBittorrent, Thunderbird, Docker | ✅ com `--method none` + configuração manual |
| Apps nativos que ignoram proxy | jogos, muitos apps C/C++, alguns atualizadores | ❌ o `verify` detecta (conexões "OUTSIDE the proxy"); o tráfego sai pela VPN normal, sem SOCKS |
| Apps da Microsoft Store (UWP) | | ❌ sandbox impede injeção e flags |
| UDP fora de navegador (jogos, VoIP nativo) | | ❌ SOCKS5 UDP quase nenhum app suporta |

Para cobrir os que ficam de fora, existem três caminhos. Nenhum está implementado:

1. **Injeção de DLL** (estilo proxychains): intercepta `connect`/`ConnectEx`/`getaddrinfo` dentro do processo e redireciona para a porta local. Funciona na maioria dos apps nativos TCP e não mexe no firewall da Mullvad. Riscos: **anti-cheat de jogos detecta e pode banir**; não funciona em processos protegidos nem em apps da Store; não cobre UDP; exige baixar e executar um binário de terceiros (ex.: proxychains-windows).
2. **Exceção WFP restrita + TUN:** captura 100% do tráfego (TCP e UDP), inclusive por processo. Exige alterar o firewall da Mullvad (discutido antes).
3. **Driver próprio** (WFP connect-redirect): o caminho de produto comercial (Proxifier), mas exige um driver de kernel assinado. Inviável aqui.

`--args "..."` acrescenta argumentos. `--allow-udp` libera UDP para chamadas de voz e vídeo, mas **esse UDP sai pela VPN direta, fora do SOCKS**.

### Docker

```powershell
mullsocks app add docker --method none --exit de-fra-wg-socks5-002
docker run --rm -e ALL_PROXY=socks5h://host.docker.internal:2083 curlimages/curl:8.11.1 https://am.i.mullvad.net/json
```

Testado: o container saiu por `de-fra-wg-socks5-002` (IP diferente do Firefox, que usa `-001`).

## Interface no terminal (TUI)

```powershell
mullsocks          # abre a interface (ou: mullsocks tui)
```

Interface em inglês: fundo preto, texto branco e botões quadrados, tudo clicável com o mouse. Prints reais em [`docs/images/`](images/).

**Organização:** à esquerda fica um globo em braille (terra branca, mar vazio) centrado no servidor que o item selecionado usa, marcado em verde; a máscara de terra vem do Natural Earth 1:50m (domínio público, `scripts/gen_landmask.py`) e as coordenadas vêm do `mullvad relay list`. O globo some em janelas estreitas. À direita, a lista de saídas. O **Windows** fica sempre no topo, depois cada programa, e por último **+ Add program**. Ao lado, o **inspetor** do item selecionado, com campos editáveis e botões que agem só sobre ele. Embaixo fica a atividade; no rodapé, os atalhos que valem para a seleção atual.

```
 mullsocks                                   ● Engine on pid 22192   ✓ Mullvad se-got-wg-004
 ──────────────────────────────────────────────────────────────────────────────────────────
  Exits  3 program(s) + Windows      firefox-dev  C:\Program Files\Firefox Developer…
                                     Exit      de · Germany · any server            e ›
  Windows       br         ○ off     In use    de-fra-wg-socks5-001
  ╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌               185.213.155.190 · verified
 ▌firefox-dev   de         ✓         Method    Firefox profile                      m ›
  discord       relay      ✓         UDP       Blocked · TCP only through the proxy u ›
  docker        jp         ✓         Port      127.0.0.1:2081
                                     ┌──────┐ ┌────────┐ ┌────────────┐
  + Add program                      │ Open │ │ Verify │ │ Remove [d] │
                                     └──────┘ └────────┘ └────────────┘
 ──────────────────────────────────────────────────────────────────────────────────────────
  22:40:29 ✓ verified everything: all good
 ──────────────────────────────────────────────────────────────────────────────────────────
 ↑↓ select  e exit  m method  u udp  o open  v verify  d remove  ·  s engine  V verify all
```

- **Cada programa tem a sua saída:** país, cidade, servidor específico ou o relay conectado. O campo *In use* mostra o servidor e o IP realmente usados, depois de verificar.
- **O Windows tem configuração separada:** saída própria (botão **Change Region**, `c`), ligar/desligar (`w`), porta e exceções de rede local. Mudar o Windows nunca altera os programas, e vice-versa.
- **Seletor de saída em duas colunas:** países à esquerda, com o número de servidores; à direita, "qualquer servidor no país", cada cidade e cada servidor. Digitar busca por país, cidade ou servidor, e o seletor abre já na saída atual.
- Depois de salvar uma mudança com o motor ligado, a interface pergunta se deve reiniciá-lo para aplicar.

### Atalhos

| tecla | ação |
|---|---|
| `↑ ↓` | selecionar Windows, um programa ou *Add program* |
| `enter` | ação principal da linha (Open / Turn on / Add) ou o campo/botão em foco |
| `tab` `← →` | mover entre campos e botões do inspetor |
| `c` | **Change Region**: saída do item selecionado (país, cidade ou servidor) |
| `x` | **Close all**: fecha todas as cópias abertas do programa (inclusive na bandeja) para reabrir pela proxy |
| `m` | trocar o método (Automatic, Firefox profile, Chromium flags + Node, Java, env, manual) |
| `u` | liberar/bloquear UDP fora do proxy |
| `o` `v` `d` | abrir, verificar, remover o programa |
| `w` `g` | proxy do Windows: ligar/desligar, escolher a saída (de qualquer linha) |
| `a` | adicionar programa |
| `s` `r` | ligar/desligar, reiniciar o motor (clicar em "Engine on/off" também alterna) |
| `V` | verificar tudo |
| `?` `q` | ajuda, sair (o motor continua rodando) |

Nos botões, a letra sublinhada é o atalho; quando ela não aparece no nome, vem entre colchetes (`Remove [d]`).

### Terminal

- **Requer** um terminal interativo, UTF-8 e no mínimo 80x24. Abaixo disso, a interface mostra um aviso em vez de quebrar o layout.
- Em terminais com menos de 32 linhas, o painel de detalhes entra no modo compacto.
- **Recomendado:** Windows Terminal, que tem truecolor. Em terminais de 256 ou 16 cores, o preto e o branco continuam iguais.
- `NO_COLOR=1` remove as cores, mas os símbolos `✓ ! ✗ ·` continuam indicando o estado: nada depende só de cor.
- Fora de um terminal (pipe ou script), `mullsocks` sem argumentos mostra a ajuda da CLI, e todos os comandos continuam funcionando sem a interface.
- **Mouse:** clique em qualquer botão, linha da lista, servidor da lista de saídas, campo do formulário (Method e UDP alternam ao clicar) ou em Yes/No. A roda do mouse rola a lista. No Windows Terminal funciona direto; em terminais sem suporte a mouse, tudo continua funcionando pelo teclado.

## Verificação (`verify`)

Por programa:

1. **Saída:** uma requisição pela porta do programa a `am.i.mullvad.net` precisa voltar como "SOCKS through WireGuard", com o hostname esperado.
2. **DNS:** um nome único é resolvido pela porta, e a API de vazamento da Mullvad precisa ver só resolvedores da Mullvad.
3. **Programa:** lê as tabelas de sockets do Windows para **todos os processos** daquele executável, comparando pelo caminho completo. Assim, o Firefox normal não se confunde com o Firefox Developer. O resultado classifica cada conexão:
   - `todas pelo proxy` → ok;
   - `FORA do proxy` → **falha**: o programa ignorou o proxy (ele ainda sai pela VPN, com o IP da Mullvad, mas não pelo SOCKS). `--details` mostra os destinos;
   - `porta de outro programa` → falha;
   - sockets UDP fora do loopback → aviso (mDNS, descoberta local ou WebRTC).

O `launch` roda essa verificação automaticamente depois de abrir o programa. Se o programa já estiver aberto, o `launch` recusa, porque ele só receberia uma "nova janela" e manteria a configuração antiga. Feche o programa (inclusive da bandeja) ou use `--force`.

## Logs e privacidade

`%LOCALAPPDATA%\mullsocks\mullsocks.log` registra só o ciclo de vida do motor e o estado da Mullvad. Destinos e conteúdo nunca são registrados no modo padrão. `config set log_level debug` registra destinos e deve ser usado só para diagnóstico.

## Recuperação

A única configuração do sistema alterada é o **proxy do Windows**, e só quando ele está ligado. Antes de mudá-lo, o mullsocks salva os seus valores originais em `%LOCALAPPDATA%\mullsocks\sysproxy-backup.json`: ativação, servidor, exceções e script PAC; um valor que não existia volta a não existir. O `stop` e o `system off` restauram esse backup exatamente (testado na sua máquina).

Se o mullsocks travar ou o PC reiniciar com o proxy do Windows ligado, o Windows continua apontando para uma porta morta. Os programas que seguem o proxy do sistema **ficam sem internet (fail-closed) até você agir**, e não saem por fora. A TUI mostra isso em destaque, e o `verify` acusa. Para resolver:

```powershell
mullsocks restore     # devolve as suas configurações de proxy (ou apenas desliga, se o backup sumiu)
```

Ou pela tela do Windows: Configurações → Rede e Internet → Proxy → desligar "Usar um servidor proxy". Os perfis de navegador ficam em `%LOCALAPPDATA%\mullsocks\profiles` e podem ser apagados.

## Limitações

- **Programas que ignoram as configurações de proxy não podem ser forçados** sem mexer no firewall da Mullvad. O `verify` detecta isso e falha. Esse tráfego sai pela VPN normal, sem o SOCKS, mas não vaza para a sua operadora.
- **UDP:** SOCKS via navegador e Electron é só TCP. Por padrão, o WebRTC e o QUIC ficam restritos, e isso pode quebrar chamadas de voz e vídeo (Discord). `--allow-udp` libera, mas esse UDP sai fora do SOCKS.
- O Firefox usa um **perfil dedicado**: favoritos e logins do perfil normal não aparecem nele.
- O `10.64.0.1` muda de saída se a Mullvad trocar de relay. Para um IP fixo por programa, use um relay nomeado (`--exit de-fra-wg-socks5-001`).
- Os hostnames `*-wg-socks5-*` só funcionam com a VPN ativa. Alguns nomes antigos não existem mais; use `mullsocks servers`.

## Ícone

O ícone do `.exe` é `assets/mullsocks.ico`, embutido pelo `rsrc_windows_amd64.syso` (o `go build` o inclui sozinho). Na barra de tarefas, o gato só aparece no console clássico (conhost); o Windows Terminal sempre mostra o ícone dele. `mullsocks shortcut` cria atalhos na área de trabalho e no menu Iniciar que abrem a TUI no console clássico (fixe pela barra de tarefas a partir daí). Para trocar o ícone, substitua o `.ico` e rode `python -I scripts/gen_icon_syso.py assets/mullsocks.ico rsrc_windows_amd64.syso`.

## Testes

`go test -ldflags=-checklinkname=0 ./...` cobre:
- a configuração;
- o motor: a configuração gerada é validada pelo parser do sing-box, e os testes confirmam que cada app tem sua própria saída, que não há rota direta, que todas as saídas ficam presas à interface Mullvad e que tráfego não reconhecido é rejeitado;
- o launcher: flags, `user.js`, variáveis de ambiente, curinga com a versão mais nova e `%VAR%`;
- a classificação de conexões: o caminho completo distingue programas, e cada tipo de conexão é contado;
- o parsing da CLI da Mullvad;
- a TUI, sem terminal real (headless): sequências de teclas, cliques do mouse nas coordenadas reais de cada botão, linha, campo e opção, roda do mouse, formulário, seletor de servidores, confirmação, botões desabilitados, e o layout cabendo em 80x24, 110x32, 140x45 e 200x60 em todas as telas.
