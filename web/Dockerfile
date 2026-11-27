# 免模拟交叉构建：前端静态文件与 Caddyfile 由 build.sh 在宿主机准备好，本镜像仅 COPY，无 RUN。
FROM docker.io/library/caddy:2-alpine
COPY Caddyfile /etc/caddy/Caddyfile
COPY dist/ /srv/
EXPOSE 80
