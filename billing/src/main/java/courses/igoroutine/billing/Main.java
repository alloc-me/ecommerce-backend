package courses.igoroutine.billing;

import io.grpc.Server;
import io.grpc.ServerBuilder;
import io.grpc.health.v1.HealthCheckResponse.ServingStatus;
import io.grpc.protobuf.services.HealthStatusManager;
import io.grpc.protobuf.services.ProtoReflectionService;
import java.io.IOException;
import java.util.concurrent.TimeUnit;

public final class Main {
    private static final int DEFAULT_GRPC_PORT = 50054;
    private static final int SHUTDOWN_SECONDS = 5;
    private static final String SERVICE_NAME = "ecommerce.billing.v1.Billing";

    public static void main(String[] args) throws Exception {
        int port = grpcPort();
        HealthStatusManager health = new HealthStatusManager();
        BillingService service = new BillingService();
        Server server = startGrpcServer(port, service, health);

        Runtime.getRuntime().addShutdownHook(new Thread(
            () -> shutdown(server, health), "billing-shutdown"));
        System.out.println("billing listening on " + port);
        server.awaitTermination();
    }

    private static int grpcPort() {
        return Integer.parseInt(System.getenv().getOrDefault(
            "GRPC_PORT", Integer.toString(DEFAULT_GRPC_PORT)));
    }

    private static Server startGrpcServer(
        int port, BillingService service, HealthStatusManager health
    ) throws IOException {
        Server server = ServerBuilder.forPort(port)
            .addService(service)
            .addService(health.getHealthService())
            .addService(ProtoReflectionService.newInstance())
            .build()
            .start();
        health.setStatus("", ServingStatus.SERVING);
        health.setStatus(SERVICE_NAME, ServingStatus.SERVING);
        return server;
    }

    private static void shutdown(Server server, HealthStatusManager health) {
        health.enterTerminalState();
        server.shutdown();
        try {
            if (!server.awaitTermination(SHUTDOWN_SECONDS, TimeUnit.SECONDS)) {
                server.shutdownNow();
            }
        } catch (InterruptedException exception) {
            server.shutdownNow();
            Thread.currentThread().interrupt();
        }
    }

    private Main() {}
}
