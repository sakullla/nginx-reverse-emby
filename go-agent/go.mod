module github.com/sakullla/nginx-reverse-emby/go-agent

go 1.27.4

require (
	github.com/oschwald/maxminddb-golang/v2 v2.9.1
	github.com/quic-go/quic-go v0.66.0
	github.com/sakullla/nginx-reverse-emby/plugin-sdk v0.0.0
	github.com/tetratelabs/wazero v1.12.0
	golang.org/x/crypto v0.59.0
	golang.org/x/net v0.63.0
	golang.org/x/sys v0.50.0
	google.golang.org/grpc v1.85.0
	google.golang.org/protobuf v1.36.12
)

replace github.com/sakullla/nginx-reverse-emby/plugin-sdk => ../plugin-sdk

require (
	github.com/quic-go/qpack v0.6.0 // indirect
	go.uber.org/mock v0.6.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261202194610-22e8acf14972 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)
