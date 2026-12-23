package courses.igoroutine.billing.antifraud;

import java.io.IOException;
import java.util.Properties;

public record LogisticModel(String version, double bias, double amountWeight, double velocityWeight, double threshold) {
    public record Assessment(double score, double amountFeature, double velocityFeature,
                             double amountContribution, double velocityContribution, boolean declined) {}

    public LogisticModel {
        if (version == null || version.isBlank() || !Double.isFinite(bias) || !Double.isFinite(amountWeight)
            || !Double.isFinite(velocityWeight) || !(threshold > 0 && threshold < 1)) {
            throw new IllegalArgumentException("invalid model");
        }
    }
    public static double sigmoid(double value) {
        if (value >= 0) {
            return 1.0 / (1.0 + Math.exp(-value));
        }
        double exp = Math.exp(value);
        return exp / (1.0 + exp);
    }
    public static double amountFeature(long amountMinor) {
        return Math.min(1.0, Math.log1p(amountMinor / 100.0) / Math.log1p(100000.0));
    }

    public static double velocityFeature(int recentAttempts) {
        return Math.min(1.0, recentAttempts / 10.0);
    }
    public Assessment assess(long amountMinor, int recentAttempts) {
        if (amountMinor <= 0 || recentAttempts < 0) {
            throw new IllegalArgumentException("invalid features");
        }
        double a = amountFeature(amountMinor), v = velocityFeature(recentAttempts);
        double score = sigmoid(bias + amountWeight * a + velocityWeight * v);
        return new Assessment(score, a, v, amountWeight * a, velocityWeight * v, score >= threshold);
    }
    public static LogisticModel load() {
        Properties p = new Properties();
        try (var stream = LogisticModel.class.getResourceAsStream("/antifraud/model.properties")) {
            if (stream == null) {
                throw new IllegalStateException("missing fraud model");
            }
            p.load(stream);
            return new LogisticModel(p.getProperty("version"), Double.parseDouble(p.getProperty("bias")),
                Double.parseDouble(p.getProperty("amount_weight")), Double.parseDouble(p.getProperty("velocity_weight")),
                Double.parseDouble(p.getProperty("threshold")));
        } catch (IOException | NumberFormatException exception) {
            throw new IllegalStateException("cannot load fraud model", exception);
        }
    }
}
