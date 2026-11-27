# 免模拟交叉构建：二进制/证书/时区由 build.sh 在宿主机准备好放入 context，本镜像无任何 RUN 指令。
# 支持 ARM 宿主机构建 amd64 目标镜像（线上 x64）或 arm64（本机运行）。
FROM scratch
ENV TZ=Asia/Shanghai
COPY ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY Asia/Shanghai /usr/share/zoneinfo/Asia/Shanghai
COPY server-bin /app/server
WORKDIR /app
EXPOSE 8081
CMD ["/app/server"]
