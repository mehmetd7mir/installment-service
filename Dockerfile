# ---- Aşama 1: derleme (builder) ----
# Go derleyicisi büyük bir imajda gelir (~800 MB). Sadece derlemek için kullanıp sonra atacağız.
# --platform=$BUILDPLATFORM: derleyiciyi hep BU makinenin mimarisinde çalıştır (emülasyon yok, hızlı).
# Hedef mimariyi (amd64/arm64) Go'ya GOOS/GOARCH ile söyleyip "cross-compile" yapıyoruz.
FROM --platform=$BUILDPLATFORM golang:1.27 AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src

# Önce sadece bağımlılık dosyaları: kod değişse bile bu katman cache'ten gelir (hızlı build).
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# CGO_ENABLED=0: C kütüphanesine bağımlı olmayan, tek parça statik binary üret.
# -ldflags="-s -w": debug bilgisini at, dosya küçülsün.
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /out/api ./cmd/api

# ---- Aşama 2: çalıştırma (runtime) ----
# distroless: içinde shell, paket yöneticisi yok -> küçük ve saldırı yüzeyi az.
# :nonroot -> süreç root değil, yetkisiz kullanıcıyla çalışır.
FROM gcr.io/distroless/static-debian13:nonroot

# TODO(Mehmet) #1: builder aşamasından /out/api dosyasını bu imaja /api olarak kopyala.
# İpucu: COPY --from=<aşama adı> <kaynak> <hedef>. Aşama adını en üstte "AS ..." ile verdik.
COPY --from=builder /out/api /api

# TODO(Mehmet) #2: uygulamanın PORT env'inin varsayılanı. Kodda varsayılan neydi?
ENV PORT=8080

# EXPOSE sadece belgeleme amaçlıdır (portu gerçekten açan -p / Service'tir).
EXPOSE 8080

# TODO(Mehmet) #3: konteyner başlayınca çalışacak dosyanın yolu. Yukarıda nereye kopyaladık?
ENTRYPOINT ["/api"]
