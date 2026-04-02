package protocol

import (
	"io"
	"net"
)

// Relay копирует трафик между двумя соединениями в обоих направлениях.
// Ждёт завершения обоих горутин перед выходом.
func Relay(client, remote net.Conn) {
	done := make(chan struct{}, 2)

	go func() {
		defer func() { done <- struct{}{} }()
		io.Copy(remote, client)
		// сигнализируем удалённому концу что входящих данных больше не будет
		if tc, ok := remote.(*net.TCPConn); ok {
			tc.CloseWrite()
		}
	}()

	go func() {
		defer func() { done <- struct{}{} }()
		io.Copy(client, remote)
		if tc, ok := client.(*net.TCPConn); ok {
			tc.CloseWrite()
		}
	}()

	<-done
	<-done
}
