# luoan 游戏服务器 - 统一构建入口
# 用法：make build / make gate / make login / make logic / make chat / make battle / make proto / make vet

.PHONY: build gate login logic chat battle proto proto-doc vet test tidy fmt

build:
	go build ./...

test:
	go test ./...

gate:
	go run ./cmd/gate -config=configs/gate/gate.yaml

login:
	go run ./cmd/login -config=configs/login/login.yaml

logic:
	go run ./cmd/logic -config=configs/logic/logic.yaml

chat:
	go run ./cmd/chat -config=configs/chat/chat.yaml

battle:
	go run ./cmd/battle -config=configs/battle/battle.yaml

proto:
	protoc -I. --go_out=. --go-grpc_out=. api/proto/gate/v1/gate.proto api/proto/login/v1/login.proto api/proto/logic/v1/logic.proto api/proto/chat/v1/chat.proto api/proto/battle/v1/battle.proto

proto-doc:
	go run ./cmd/protodoc

vet:
	go vet ./...

tidy:
	go mod tidy

# 用 go fmt 包路径格式化（跨平台；不含 api/ 生成代码，生成代码勿格式化）
fmt:
	go fmt ./cmd/... ./internal/... ./data/...

fmt-check:
	go fmt -l ./cmd/... ./internal/... ./data/...
