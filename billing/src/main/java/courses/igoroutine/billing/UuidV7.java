package courses.igoroutine.billing;

import java.security.SecureRandom;
import java.time.Clock;
import java.util.UUID;
import java.util.regex.Pattern;

public final class UuidV7 {
    private static final Pattern PATTERN = Pattern.compile(
        "^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$",
        Pattern.CASE_INSENSITIVE);
    private static final SecureRandom RANDOM = new SecureRandom();
    private static long lastMillis = -1;
    private static int sequence;
    public static boolean valid(String value) {
        return value != null && PATTERN.matcher(value).matches();
    }

    public static synchronized String next() {
        return next(Clock.systemUTC().millis());
    }

    static synchronized String next(long millis) {
        if (millis > lastMillis) {
            lastMillis = millis;
            sequence = RANDOM.nextInt(4096);
        } else if (++sequence > 4095) {
            lastMillis++;
            sequence = 0;
        }
        long most = ((lastMillis & 0xffffffffffffL) << 16) | 0x7000L | sequence;
        long least = (RANDOM.nextLong() & 0x3fffffffffffffffL) | 0x8000000000000000L;
        return new UUID(most, least).toString();
    }

    private UuidV7() {}
}
