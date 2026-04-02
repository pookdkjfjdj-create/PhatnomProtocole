package main

import (
	"crypto/tls"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net"
	"strings"

	"github.com/yourusername/gost/config"
	"github.com/yourusername/gost/protocol"
)

func main() {
	cfgPath := flag.String("config", "client.json", "path to config file")
	localAddr := flag.String("listen", "127.0.0.1:1080", "local SOCKS5 listen address")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	uuid, err := parseUUID(cfg.UUID)
	if err != nil {
		log.Fatalf("bad uuid: %v", err)
	}

	ln, err := net.Listen("tcp", *localAddr)
	if err != nil {
		log.Fatalf("listen socks5: %v", err)
	}
	log.Printf("GOST client SOCKS5 on %s -> %s:%d", *localAddr, cfg.Address, cfg.Port)

	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("accept: %v", err)
			continue
		}
		go handleSocks5(conn, cfg, uuid)
	}
}

// handleSocks5 принимает SOCKS5 подключение от браузера/системы
// и туннелирует его через GOST-сервер
func handleSocks5(client net.Conn, cfg *config.Config, uuid [16]byte) {
	defer client.Close()

	// --- SOCKS5 хендшейк ---
	// 1. Клиент: VER=5, NMETHODS, METHODS
	buf := make([]byte, 2)
	if _, err := client.Read(buf); err != nil || buf[0] != 0x05 {
		return
	}
	nmethods := int(buf[1])
	methods := make([]byte, nmethods)
	client.Read(methods)

	// Отвечаем: VER=5, METHOD=0 (no auth)
	client.Write([]byte{0x05, 0x00})

	// 2. Клиент: VER, CMD, RSV, ATYP, DST.ADDR, DST.PORT
	header := make([]byte, 4)
	if _, err := client.Read(header); err != nil {
		return
	}
	if header[0] != 0x05 || header[1] != 0x01 { // только CONNECT
		client.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0}) // command not supported
		return
	}

	var host string
	var port uint16

	switch header[3] {
	case 0x01: // IPv4
		addr := make([]byte, 4)
		client.Read(addr)
		host = net.IP(addr).String()
	case 0x03: // domain
		lenB := make([]byte, 1)
		client.Read(lenB)
		domain := make([]byte, lenB[0])
		client.Read(domain)
		host = string(domain)
	case 0x04: // IPv6
		addr := make([]byte, 16)
		client.Read(addr)
		host = net.IP(addr).String()
	default:
		return
	}

	portB := make([]byte, 2)
	client.Read(portB)
	port = uint16(portB[0])<<8 | uint16(portB[1])

	// Отвечаем: успех
	client.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})

	// --- Подключаемся к GOST-серверу ---
	serverAddr := fmt.Sprintf("%s:%d", cfg.Address, cfg.Port)
	tlsCfg := &tls.Config{
		ServerName: cfg.Address, // SNI — имя сервера
		MinVersion: tls.VersionTLS13,
	}

	remote, err := tls.Dial("tcp", serverAddr, tlsCfg)
	if err != nil {
		log.Printf("dial server: %v", err)
		return
	}
	defer remote.Close()

	// Отправляем GOST-хендшейк
	if err := protocol.WriteRequest(remote, uuid, protocol.CmdTCP, host, port); err != nil {
		log.Printf("write request: %v", err)
		return
	}

	log.Printf("tunneling %s:%d via %s", host, port, serverAddr)
	protocol.Relay(client, remote)
}

func parseUUID(s string) ([16]byte, error) {
	s = strings.ReplaceAll(s, "-", "")
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 16 {
		return [16]byte{}, fmt.Errorf("invalid uuid: %s", s)
	}
	var uuid [16]byte
	copy(uuid[:], b)
	return uuid, nil
}
