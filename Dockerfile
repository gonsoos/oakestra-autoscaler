FROM golang:alpine AS build-stage

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /bin/ ./cmd/root-autoscaler ./cmd/cluster-autoscaler

FROM gcr.io/distroless/static-debian13:latest@sha256:4c2cd1dee442c9a99924a378c7c126fac8fef14771579ef567c3f2bdd7a5122a

# One image for both components: run /root-autoscaler at root level and
# /cluster-autoscaler at cluster level (the addon descriptors set the command).
COPY --from=build-stage /bin/root-autoscaler /bin/cluster-autoscaler /

CMD ["/root-autoscaler"]
