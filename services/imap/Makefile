run:
	go run ./cmd/server

tidy:
	go mod tidy

test-ping:
	curl -s http://127.0.0.1:$(PORT)/imap/ping | jq

test-list:
	curl -s "http://127.0.0.1:$(PORT)/imap/messages?limit=5" | jq

test-full:
	curl -s "http://127.0.0.1:$(PORT)/imap/messages/full?limit=1" | jq '.messages[0] | keys'
