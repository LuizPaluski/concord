# Concord

Chat de texto, voz e transmissão de tela para você e seus amigos, rodando no seu próprio servidor. Parecido com o Discord, mas os dados ficam com você e não tem nada pago.

*A self-hosted Discord alternative for small friend groups: text, voice, screen sharing, Windows app. AGPL-3.0.*

![Concord em uso](docs/screenshots/demo.gif)

## O que tem

**Chat**
- Grupos com canais de texto e de voz, entrada só por convite
- Mensagens diretas
- Responder, editar, apagar, reações com emoji e menções com @
- Fotos e vídeos (até 100 MB), links clicáveis e enquetes
- "Fulano está digitando…" e notificações na área de trabalho

**Voz e tela**
- Voz com supressão de ruído (RNNoise), que corta teclado e ventilador
- Transmissão de tela em até 1440p 60 fps, com o som do jogo ou da janela, mesmo com fone USB
- Câmera, com foco numa transmissão quando várias pessoas transmitem ao mesmo tempo
- Apertar para falar, com tecla do teclado ou botão lateral do mouse, funcionando com o jogo aberto
- Atalho global para mutar, volume por pessoa e soundboard por grupo
- Assistir YouTube junto na call e ouvir Spotify junto (opcional, cada um com o próprio Premium)

**Perfil e o resto**
- Foto, banner (GIF também), cores, efeitos no nome e "sobre mim"
- Status: online, ausente, não perturbe e invisível, com frase e "Jogando X" automático
- 7 temas, entre eles claro, meia-noite, ameixa e oceano
- Atualização automática: o aviso chega na hora em que sai versão nova

| Chat | Perfil | Temas |
|---|---|---|
| ![Chat com enquete e reações](docs/screenshots/chat.png) | ![Cartão de perfil](docs/screenshots/perfil.png) | ![Tema Ameixa](docs/screenshots/tema.png) |

## Como usar

O Concord tem duas partes: o **app**, que cada pessoa instala, e o **servidor**, que uma pessoa do grupo hospeda.

1. Alguém do grupo sobe o servidor numa VPS (veja abaixo).
2. Todo mundo baixa o app em [Releases](../../releases/latest) (`Concord-Instalador.exe`, Windows 10 ou 11).
3. No app, cada um digita o endereço do servidor e entra com o convite que o dono gerou.

O mesmo app funciona com qualquer servidor Concord. Ninguém precisa compilar nada.

> O instalador não é assinado (certificado de assinatura é pago), então o Windows mostra o aviso "O Windows protegeu o computador" na primeira vez. Clique em **Mais informações** e em **Executar assim mesmo**. As atualizações seguintes não mostram o aviso.

## Hospedando o servidor

Precisa de uma VPS com Docker. Uma de 1 vCPU e 1 GB de RAM dá conta de um grupo pequeno. O que pesa é a banda de saída quando várias pessoas assistem uma transmissão: em 1080p60, cada espectador recebe uns 8 Mbps.

```sh
git clone https://github.com/LuizPaluski/concord.git
cd concord/deploy
cp .env.example .env
nano .env                      # domínios e LIVEKIT_SECRET (openssl rand -hex 24)
docker compose up -d --build
docker compose logs concord    # mostra o convite inicial
```

Os dois domínios do `.env` precisam apontar para o IP da VPS. Sem domínio próprio, use o [sslip.io](https://sslip.io): `chat.SEU.IP.sslip.io` e `lk.SEU.IP.sslip.io` funcionam sem configurar nada. O HTTPS é automático (Caddy + Let's Encrypt).

Libere no firewall da VPS e do provedor: `80/tcp`, `443/tcp`, `7881/tcp` e `7882/udp`.

Quem usar o convite inicial vira dono do primeiro grupo. Depois, convites novos saem pelo menu do grupo, em **Convidar pessoas**.

O servidor guarda um backup diário do banco em `/data/backups`, dentro do volume `concord`, e mantém 14 dias. Copie esses arquivos para fora da VPS de vez em quando.

### Spotify (opcional)

Para ligar o "ouvir junto":
1. Crie um app em [developer.spotify.com](https://developer.spotify.com/dashboard) com a Redirect URI `http://127.0.0.1:43821/callback`, marcando Web API.
2. Coloque o Client ID em `SPOTIFY_CLIENT_ID` no `.env` e reinicie o servidor.

Enquanto o app do Spotify estiver em modo de desenvolvimento, só entram as contas cadastradas em **User Management**, no máximo 25.

## Desenvolvimento

Estrutura:
- `server/`: API e WebSocket em Go, com SQLite num arquivo só.
- `client/`: app desktop em Electron e Svelte 5.
- `client/audio/`: programa Go que captura o som da tela pelo loopback por processo do Windows e lê o teclado para o apertar para falar.
- `deploy/`: Caddy, servidor e [LiveKit](https://livekit.io) (voz e vídeo) no Docker Compose.

Rodando local:

```sh
docker run --rm -p 7880:7880 -p 7881:7881 -p 7882:7882/udp \
  livekit/livekit-server:v1.13.11 --dev --bind 0.0.0.0 --node-ip 127.0.0.1

cd server
LIVEKIT_URL=ws://localhost:7880 LIVEKIT_KEY=devkey LIVEKIT_SECRET=secret go run .

# em outro terminal
cd client
npm install && npm --prefix frontend install
npm start
```

No app, o servidor é `http://localhost:8080`. Testes do servidor: `cd server && go test ./...`.

Para gerar o instalador, rode `cd client && npm run dist`. Precisa de Go para compilar o `concord-audio.exe`, e sai em `client/release/`. O app procura atualização nas releases deste repositório. Num fork, troque `publish` em `client/package.json` e o endereço em `server/releases.go`. Mantenha o nome `Concord-Instalador.exe`: as versões antigas procuram exatamente esse arquivo.

## Créditos

- Sons de interface: Google, [Material Design sound resources](https://github.com/nana-4/materia-sound-theme), CC-BY 4.0
- Sons de natal: guizos e sinos do Wikimedia Commons, CC0 (detalhes em `client/frontend/public/sounds/CREDITOS.txt`)
- Som de tiro: Vincent Sevedge, [Gunshot sounds](https://opengameart.org/content/gunshot-sounds), CC-BY 3.0
- Supressão de ruído: [RNNoise](https://jmvalin.ca/demo/rnnoise/) via [@sapphi-red/web-noise-suppressor](https://github.com/sapphi-red/web-noise-suppressor)
- Ícones: [Lucide](https://lucide.dev), ISC

## Licença

O Concord é um projeto independente, sem nenhuma relação com o Discord Inc.

[AGPL-3.0](LICENSE). Pode usar, modificar e hospedar à vontade. Se oferecer uma versão modificada para outras pessoas usarem pela internet, publique o código dela também.
