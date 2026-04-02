package protocol

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
)

// Формат пакета:
// [1 байт версия = 0x01]
// [16 байт UUID]
// [1 байт команда: 0x01=TCP, 0x02=UDP]
// [1 байт тип адреса: 0x01=IPv4, 0x03=domain, 0x04=IPv6]
// [адрес: 4/16 байт или 1 байт длина + N байт домен]
// [2 байта порт, big-endian]

const (
	Version    = 0x01
	CmdTCP     = 0x01
	CmdUDP     = 0x02
	AtypIPv4   = 0x01
	AtypDomain = 0x03
	AtypIPv6   = 0x04
)

type Request struct {
	UUID    [16]byte
	Command byte
	Address string
	Port    uint16
}

// Destination возвращает строку "host:port"
func (r *Request) Destination() string {
	return fmt.Sprintf("%s:%d", r.Address, r.Port)
}

// ReadRequest читает и парсит запрос клиента
func ReadRequest(conn net.Conn) (*Request, error) {
	// версия
	ver := make([]byte, 1)
	if _, err := io.ReadFull(conn, ver); err != nil {
		return nil, fmt.Errorf("read version: %w", err)
	}
	if ver[0] != Version {
		return nil, fmt.Errorf("unsupported version: %d", ver[0])
	}

	req := &Request{}

	// UUID
	if _, err := io.ReadFull(conn, req.UUID[:]); err != nil {
		return nil, fmt.Errorf("read uuid: %w", err)
	}

	// команда
	cmd := make([]byte, 1)
	if _, err := io.ReadFull(conn, cmd); err != nil {
		return nil, fmt.Errorf("read command: %w", err)
	}
	req.Command = cmd[0]

	// тип адреса
	atyp := make([]byte, 1)
	if _, err := io.ReadFull(conn, atyp); err != nil {
		return nil, fmt.Errorf("read atyp: %w", err)
	}

	switch atyp[0] {
	case AtypIPv4:
		addr := make([]byte, 4)
		if _, err := io.ReadFull(conn, addr); err != nil {
			return nil, fmt.Errorf("read ipv4: %w", err)
		}
		req.Address = net.IP(addr).String()

	case AtypDomain:
		lenB := make([]byte, 1)
		if _, err := io.ReadFull(conn, lenB); err != nil {
			return nil, fmt.Errorf("read domain len: %w", err)
		}
		domain := make([]byte, lenB[0])
		if _, err := io.ReadFull(conn, domain); err != nil {
			return nil, fmt.Errorf("read domain: %w", err)
		}
		req.Address = string(domain)

	case AtypIPv6:
		addr := make([]byte, 16)
		if _, err := io.ReadFull(conn, addr); err != nil {
			return nil, fmt.Errorf("read ipv6: %w", err)
		}
		req.Address = net.IP(addr).String()

	default:
		return nil, fmt.Errorf("unknown atyp: %d", atyp[0])
	}

	// порт
	portB := make([]byte, 2)
	if _, err := io.ReadFull(conn, portB); err != nil {
		return nil, fmt.Errorf("read port: %w", err)
	}
	req.Port = binary.BigEndian.Uint16(portB)

	return req, nil
}

// WriteRequest отправляет запрос на сервер (используется клиентом)
func WriteRequest(conn net.Conn, uuid [16]byte, cmd byte, host string, port uint16) error {
	buf := []byte{Version}
	buf = append(buf, uuid[:]...)
	buf = append(buf, cmd)

	ip := net.ParseIP(host)
	if ip == nil {
		// domain
		buf = append(buf, AtypDomain)
		buf = append(buf, byte(len(host)))
		buf = append(buf, []byte(host)...)
	} else if ip4 := ip.To4(); ip4 != nil {
		buf = append(buf, AtypIPv4)
		buf = append(buf, ip4...)
	} else {
		buf = append(buf, AtypIPv6)
		buf = append(buf, ip.To16()...)
	}

	portB := make([]byte, 2)
	binary.BigEndian.PutUint16(portB, port)
	buf = append(buf, portB...)

	_, err := conn.Write(buf)
	return err
}
