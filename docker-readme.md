# Docker Builds

## Cocktails Mcp

The Dockerfiles live at the repo root; build from the root context.

``` bash
docker build -t cocktails-mcp -f ./Dockerfile .

docker run --restart=always -d --name cocktails-mcp -p 3001:7999 cocktails-mcp
```