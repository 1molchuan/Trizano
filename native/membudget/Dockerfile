# The desktop program's memory budget runs it here: GTK 4.14 or later, which
# MyGo needs on Linux, on a virtual screen, with the fonts the client shows.
# Without a GPU it draws on the CPU, as MyGo does wherever Vulkan has none.
FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
      libgtk-4-1 xvfb xauth xdotool procps ca-certificates \
      fonts-noto-cjk fonts-noto-core fonts-dejavu-core \
    && rm -rf /var/lib/apt/lists/*
