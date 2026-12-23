FROM golang:1.27.3 AS codegen-tool
RUN CGO_ENABLED=0 GOBIN=/tools go install github.com/easyp-tech/easyp/cmd/easyp@v0.12.4

FROM maven:3.9.9-eclipse-temurin-21 AS build
COPY --from=codegen-tool /tools/easyp /usr/local/bin/easyp
WORKDIR /build/billing
COPY billing/pom.xml ./
RUN mvn -B dependency:go-offline
COPY billing/api ./api
COPY easyp.yaml /build/easyp.yaml
COPY billing/src ./src
RUN mvn -B verify
FROM eclipse-temurin:21-jre-jammy
RUN groupadd --gid 10001 app && useradd --uid 10001 --gid app app
WORKDIR /app
COPY --from=build /build/billing/target/billing-1.0.0.jar /app/billing.jar
USER 10001:10001
EXPOSE 50054
ENTRYPOINT ["java", "-XX:MaxRAMPercentage=70", "-jar", "/app/billing.jar"]
