# Build context is services/bank-emulator.
# Empty by default. CI replaces it with its cached ~/.m2/repository (--build-context m2=...), so
# that a build does not depend on Maven Central, which sometimes refuses the runners' downloads.
# This works only while the wrapper (which fills that folder) uses the same Maven version as here.
FROM scratch AS m2

FROM maven:3.10.3-eclipse-temurin-25 AS build
WORKDIR /src
COPY pom.xml ./
COPY src ./src
# Tests need Docker (Testcontainers), so they run before the image build, not inside it.
# The libraries stay in a cache mount between builds, which starts as a copy of the m2 stage.
RUN --mount=type=cache,target=/root/.m2/repository,from=m2 mvn -q package -DskipTests

FROM gcr.io/distroless/java25-debian13:nonroot
COPY --from=build /src/target/bank-emulator.jar /bank-emulator.jar
EXPOSE 8080
ENTRYPOINT ["java", "-jar", "/bank-emulator.jar"]
