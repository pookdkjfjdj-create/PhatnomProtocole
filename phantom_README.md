# GOST — Go Obfuscated Secure Tunnel

Протокол для создания зашифрованного туннеля, замаскированного под обычный HTTPS.

## Как это работает

```
Браузер → SOCKS5 → [GOST клиент] → TLS 1.3 → [GOST сервер] → Интернет
```

- Провайдер видит обычное TLS-соединение на порт 443
- DPI не может отличить трафик от HTTPS
- Сервер при запросах от браузеров отвечает как настоящий сайт (masquerade)

## Структура проекта

```
gost/
├── cmd/
│   ├── server/main.go     ← серверная часть
│   └── client/main.go     ← клиент (SOCKS5 прокси)
├── protocol/
│   ├── handshake.go       ← формат пакетов, аутентификация
│   ├── tunnel.go          ← двунаправленная передача данных
│   └── masquerade.go      ← маскировка под HTTPS сайт
├── config/
│   └── config.go          ← конфигурация
├── server.json            ← пример конфига сервера
├── client.json            ← пример конфига клиента
└── go.mod
```

## Сборка

```bash
# сервер
go build -o gost-server ./cmd/server

# клиент
go build -o gost-client ./cmd/client
```

## Настройка сервера (VPS)

### 1. Получить TLS сертификат

```bash
# через Let's Encrypt (нужен домен)
apt install certbot
certbot certonly --standalone -d your-domain.com

# сертификаты будут в:
# /etc/letsencrypt/live/your-domain.com/fullchain.pem
# /etc/letsencrypt/live/your-domain.com/privkey.pem
```

### 2. Настроить конфиг

```json
{
  "uuid": "ваш-uuid-здесь",
  "address": "0.0.0.0",
  "port": 443,
  "cert_file": "/etc/letsencrypt/live/your-domain.com/fullchain.pem",
  "key_file": "/etc/letsencrypt/live/your-domain.com/privkey.pem",
  "masquerade_host": "example.com"
}
```

`masquerade_host` — настоящий сайт, на который сервер будет пересылать обычные браузерные запросы.
Выбирайте любой реальный HTTPS-сайт. Тогда при открытии вашего домена в браузере будет виден этот сайт.

### 3. Сгенерировать UUID

```bash
cat /proc/sys/kernel/random/uuid
# или на любом сервисе: https://www.uuidgenerator.net/
```

### 4. Запустить сервер

```bash
./gost-server -config server.json
```

## Настройка клиента

### 1. Конфиг

```json
{
  "uuid": "тот-же-uuid-что-на-сервере",
  "address": "your-domain.com",
  "port": 443
}
```

### 2. Запустить клиент

```bash
./gost-client -config client.json -listen 127.0.0.1:1080
```

Клиент запустит SOCKS5 прокси на `127.0.0.1:1080`.

### 3. Настроить браузер/систему

В системных настройках сети (или расширении FoxyProxy/SwitchyOmega):
- Тип: SOCKS5
- Хост: 127.0.0.1
- Порт: 1080

## Формат протокола

```
[1 байт]  версия = 0x01
[16 байт] UUID клиента
[1 байт]  команда: 0x01=TCP
[1 байт]  тип адреса: 0x01=IPv4, 0x03=domain, 0x04=IPv6
[N байт]  адрес (4/16 байт или 1 байт длина + домен)
[2 байта] порт (big-endian)
```

Всё это передаётся внутри TLS 1.3 соединения — снаружи виден только зашифрованный TLS.

## Возможные улучшения

- [ ] Поддержка UDP (для DNS, QUIC)
- [ ] Ротация UUID
- [ ] WebSocket транспорт (ещё лучше маскировка)
- [ ] Клиент с GUI
- [ ] Конфигурация через QR-код
