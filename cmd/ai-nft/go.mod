module ainft.local/ai-nft

go 1.22

require (
	ainft.local/contracts v0.0.0-00010101000000-000000000000
	github.com/ethereum/go-ethereum v1.14.8
	google.golang.org/grpc v1.64.1
)

require (
	golang.org/x/crypto v0.24.0 // indirect
	golang.org/x/net v0.26.0 // indirect
	golang.org/x/sys v0.21.0 // indirect
	golang.org/x/text v0.16.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20240318140521-94a12d6c2237 // indirect
	google.golang.org/protobuf v1.34.2 // indirect
)

replace ainft.local/contracts => ../../packages/contracts/go

