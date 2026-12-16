package server

import (
	"bufio"
	"crypto/tls"
	"net"
	"sync"
	"time"
)

// tlsRecordHandshake is the first byte of every TLS connection; plain HTTP starts with a letter.
const (
	tlsRecordHandshake = 0x16
	firstByteTimeout   = 10 * time.Second
)

// dualListener serves HTTPS and plain HTTP on one port: it looks at each connection's first byte.
// Plain HTTP stays so old bookmarks still work; the handler then redirects them to HTTPS.
type dualListener struct {
	inner     net.Listener
	tlsConfig *tls.Config
	useTLS    func() bool

	accepted  chan net.Conn
	done      chan struct{}
	closeOnce sync.Once
	errMutex  sync.Mutex
	err       error
}

func newDualListener(inner net.Listener, tlsConfig *tls.Config, useTLS func() bool) *dualListener {
	listener := &dualListener{inner: inner, tlsConfig: tlsConfig, useTLS: useTLS, accepted: make(chan net.Conn), done: make(chan struct{})}
	go listener.acceptLoop()
	return listener
}

func (listener *dualListener) acceptLoop() {
	for {
		conn, err := listener.inner.Accept()
		if err != nil {
			listener.errMutex.Lock()
			listener.err = err
			listener.errMutex.Unlock()
			listener.Close()
			return
		}
		// Sorted out in its own goroutine, so one silent client cannot hold up the others.
		go listener.classify(conn)
	}
}

func (listener *dualListener) classify(conn net.Conn) {
	reader := bufio.NewReader(conn)
	conn.SetReadDeadline(time.Now().Add(firstByteTimeout))
	first, err := reader.Peek(1)
	conn.SetReadDeadline(time.Time{})
	if err != nil {
		conn.Close()
		return
	}
	var result net.Conn = &peekedConn{Conn: conn, reader: reader}
	if first[0] == tlsRecordHandshake && listener.useTLS() {
		result = tls.Server(result, listener.tlsConfig)
	}
	select {
	case listener.accepted <- result:
	case <-listener.done:
		conn.Close()
	}
}

func (listener *dualListener) Accept() (net.Conn, error) {
	select {
	case conn := <-listener.accepted:
		return conn, nil
	case <-listener.done:
		listener.errMutex.Lock()
		defer listener.errMutex.Unlock()
		if listener.err != nil {
			return nil, listener.err
		}
		return nil, net.ErrClosed
	}
}

func (listener *dualListener) Close() error {
	var err error
	listener.closeOnce.Do(func() {
		close(listener.done)
		err = listener.inner.Close()
	})
	return err
}

func (listener *dualListener) Addr() net.Addr {
	return listener.inner.Addr()
}

// peekedConn hands back the byte that was peeked before reading on from the connection.
type peekedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (conn *peekedConn) Read(buffer []byte) (int, error) {
	return conn.reader.Read(buffer)
}
