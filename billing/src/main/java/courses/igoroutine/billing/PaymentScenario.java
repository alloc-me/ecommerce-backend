package courses.igoroutine.billing;

enum PaymentScenario {
    NORMAL, APPROVED, DECLINED, UNAVAILABLE, LOST_RESPONSE, DELAY;

    static final String APPROVED_USER = "01900000-0000-7000-8000-000000000001";
    static final String DECLINED_USER = "01900000-0000-7000-8000-000000000002";
    static final String LOST_RESPONSE_USER = "01900000-0000-7000-8000-000000000003";
    static final String DELAY_USER = "01900000-0000-7000-8000-000000000004";
    static final String UNAVAILABLE_USER = "01900000-0000-7000-8000-000000000005";

    static PaymentScenario forUser(String canonicalUserId) {
        return switch (canonicalUserId) {
            case APPROVED_USER -> APPROVED;
            case DECLINED_USER -> DECLINED;
            case LOST_RESPONSE_USER -> LOST_RESPONSE;
            case DELAY_USER -> DELAY;
            case UNAVAILABLE_USER -> UNAVAILABLE;
            default -> NORMAL;
        };
    }
}
