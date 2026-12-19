# Build context is services/bank-emulator.
FROM maven:3.10.3-eclipse-temurin-25 AS build
WORKDIR /src
# Dependencies first: this layer is cached until pom.xml changes.
COPY pom.xml ./
RUN mvn -q dependency:go-offline
COPY src ./src
# Tests need Docker (Testcontainers), so they run before the image build, not inside it.
RUN mvn -q package -DskipTests

FROM gcr.io/distroless/java25-debian13:nonroot
COPY --from=build /src/target/bank-emulator.jar /bank-emulator.jar
EXPOSE 8080
ENTRYPOINT ["java", "-jar", "/bank-emulator.jar"]
