FROM golang:alpine AS build-stage

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /bin/autoscaler ./cmd/root-autoscaler

FROM gcr.io/distroless/static-debian13:latest@sha256:4c2cd1dee442c9a99924a378c7c126fac8fef14771579ef567c3f2bdd7a5122a

COPY --from=build-stage /bin/autoscaler /autoscaler

ENV RESOURCE_ABSTRACTOR_URL=localhost
ENV RESOURCE_ABSTRACTOR_PORT=11011
# Address the resource abstractor uses to reach this container's hook endpoints.
ENV AUTOSCALER_URL=localhost
ENV AUTOSCALER_PORT=10005

ENTRYPOINT ["/autoscaler", "123"]