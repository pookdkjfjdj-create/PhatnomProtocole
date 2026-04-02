package config

import (
	"crypto/tls"
	"encoding/json"
	"os"
)

type Config struct {
	UUID     string `json:"uuid"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	CertFile string `json:"cert_file"`
	KeyFile  string `json:"key_file"`
	// для маскировки: сервер отдаёт этот сайт на обычные HTTPS запросы
	MasqueradeHost string `json:"masquerade_host"`
}

func Load(path string) (*Config, error) {
	f, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	return &cfg, json.Unmarshal(f, &cfg)
}

func (c *Config) TLSConfig() *tls.Config {
	cert, _ := tls.LoadX509KeyPair(c.CertFile, c.KeyFile)
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS13,
	}
}
