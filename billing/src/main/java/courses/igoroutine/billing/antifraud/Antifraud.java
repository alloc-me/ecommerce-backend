package courses.igoroutine.billing.antifraud;

import java.time.Clock;
import java.util.ArrayDeque;
import java.util.HashMap;
import java.util.Map;

public final class Antifraud {
    private static final long WINDOW_MILLIS = 10 * 60 * 1000L;
    private static final int MAX_TRACKED_ATTEMPTS = 10;
    private final LogisticModel model;
    private final Clock clock;
    private final Map<String, ArrayDeque<Long>> attempts = new HashMap<>();

    public Antifraud(LogisticModel model, Clock clock) {
        this.model = model;
        this.clock = clock;
    }

    public String modelVersion() {
        return model.version();
    }

    public synchronized LogisticModel.Assessment assessNewAttempt(String userId, long amountMinor) {
        long now = clock.millis();
        removeExpiredAttempts(now);
        var recent = attempts.computeIfAbsent(userId, unused -> new ArrayDeque<>());
        var result = model.assess(amountMinor, recent.size());
        rememberAttempt(recent, now);
        return result;
    }

    private void removeExpiredAttempts(long now) {
        attempts.entrySet().removeIf(entry -> {
            entry.getValue().removeIf(at -> at <= now - WINDOW_MILLIS);
            return entry.getValue().isEmpty();
        });
    }

    private static void rememberAttempt(ArrayDeque<Long> recent, long now) {
        if (recent.size() == MAX_TRACKED_ATTEMPTS) {
            recent.removeFirst();
        }
        recent.addLast(now);
    }
}
