package courses.igoroutine.billing;

import courses.igoroutine.billing.antifraud.Antifraud;
import courses.igoroutine.billing.antifraud.LogisticModel;
import courses.igoroutine.billing.v1.BillingGrpc;
import courses.igoroutine.billing.v1.CreatePaymentRequest;
import courses.igoroutine.billing.v1.GetPaymentRequest;
import courses.igoroutine.billing.v1.Payment;
import courses.igoroutine.billing.v1.PaymentStatus;
import courses.igoroutine.billing.v1.RiskFactor;
import io.grpc.Context;
import io.grpc.Status;
import io.grpc.StatusRuntimeException;
import io.grpc.stub.StreamObserver;
import java.time.Clock;
import java.util.HashMap;
import java.util.Locale;
import java.util.Map;

final class BillingService extends BillingGrpc.BillingImplBase {
    private static final long MAX_AMOUNT_MINOR = 4_294_967_295L;
    private static final String CURRENCY = "RUB";

    private final Map<String, Payment> attempts = new HashMap<>();
    private final Antifraud antifraud = new Antifraud(LogisticModel.load(), Clock.systemUTC());
    private record PaymentResult(Payment payment, PaymentScenario responseScenario) {}

    @Override
    public void createPayment(CreatePaymentRequest input, StreamObserver<Payment> observer) {
        try {
            validate(input);
            CreatePaymentRequest request = canonicalize(input);
            PaymentResult result = findOrCreate(request);
            if (applyResponseScenario(result.responseScenario())) {
                reply(observer, result.payment());
            }
        } catch (StatusRuntimeException exception) {
            observer.onError(exception);
        } catch (InterruptedException exception) {
            Thread.currentThread().interrupt();
            observer.onError(Status.CANCELLED.asRuntimeException());
        }
    }

    @Override
    public void getPayment(GetPaymentRequest request, StreamObserver<Payment> observer) {
        try {
            if (!UuidV7.valid(request.getExternalId())) {
                throw Status.INVALID_ARGUMENT.withDescription("invalid attempt id").asRuntimeException();
            }
            Payment payment = findAttempt(canonicalId(request.getExternalId()));
            reply(observer, payment);
        } catch (StatusRuntimeException exception) {
            observer.onError(exception);
        }
    }

    private synchronized PaymentResult findOrCreate(CreatePaymentRequest request) {
        Payment existing = attempts.get(request.getExternalId());
        if (existing != null) {
            requireSamePayload(existing, request);
            return new PaymentResult(existing, PaymentScenario.NORMAL);
        }

        PaymentScenario scenario = PaymentScenario.forUser(request.getUserId());
        requireAvailable(scenario);
        if (Context.current().isCancelled()) {
            throw Status.CANCELLED.asRuntimeException();
        }

        LogisticModel.Assessment assessment = antifraud.assessNewAttempt(
            request.getUserId(), request.getAmountMinor());
        Payment payment = buildPayment(request, assessment, scenario);
        rememberPayment(payment);
        return new PaymentResult(payment, scenario);
    }

    private synchronized Payment findAttempt(String attemptId) {
        Payment payment = attempts.get(attemptId);
        if (payment == null) {
            throw Status.NOT_FOUND.asRuntimeException();
        }
        return payment;
    }

    private static void requireAvailable(PaymentScenario scenario) {
        if (scenario == PaymentScenario.UNAVAILABLE) {
            throw Status.UNAVAILABLE.withDescription("simulated outage").asRuntimeException();
        }
    }

    private static void requireSamePayload(Payment payment, CreatePaymentRequest request) {
        boolean same = payment.getUserId().equals(request.getUserId())
            && payment.getAmountMinor() == request.getAmountMinor()
            && payment.getCurrency().equals(request.getCurrency());
        if (!same) {
            throw Status.ALREADY_EXISTS.withDescription("attempt belongs to another payment")
                .asRuntimeException();
        }
    }

    private Payment buildPayment(
        CreatePaymentRequest request, LogisticModel.Assessment assessment, PaymentScenario scenario
    ) {
        String reason = declineReason(assessment, scenario);
        return Payment.newBuilder()
            .setPaymentId(UuidV7.next())
            .setExternalId(request.getExternalId())
            .setUserId(request.getUserId())
            .setAmountMinor(request.getAmountMinor())
            .setCurrency(request.getCurrency())
            .setStatus(reason.isEmpty()
                ? PaymentStatus.PAYMENT_STATUS_SUCCEEDED
                : PaymentStatus.PAYMENT_STATUS_DECLINED)
            .setRiskScore(assessment.score())
            .setModelVersion(antifraud.modelVersion())
            .setDeclineReason(reason)
            .addRiskFactors(riskFactor("log_amount", assessment.amountFeature(), assessment.amountContribution()))
            .addRiskFactors(riskFactor("attempts_10m", assessment.velocityFeature(), assessment.velocityContribution()))
            .build();
    }

    private static String declineReason(LogisticModel.Assessment assessment, PaymentScenario scenario) {
        return switch (scenario) {
            case DECLINED -> "simulated_decline";
            case APPROVED, LOST_RESPONSE, DELAY -> "";
            default -> assessment.declined() ? "antifraud_high_risk" : "";
        };
    }

    private static RiskFactor riskFactor(String name, double value, double contribution) {
        return RiskFactor.newBuilder().setName(name).setValue(value).setContribution(contribution).build();
    }

    private void rememberPayment(Payment payment) {
        attempts.put(payment.getExternalId(), payment);
    }

    private static boolean applyResponseScenario(PaymentScenario scenario) throws InterruptedException {
        if (scenario == PaymentScenario.LOST_RESPONSE) {
            throw Status.DEADLINE_EXCEEDED.withDescription("result persisted; query GetPayment")
                .asRuntimeException();
        }
        if (scenario == PaymentScenario.DELAY) {
            Thread.sleep(1000);
            return !Context.current().isCancelled();
        }
        return true;
    }

    private static void validate(CreatePaymentRequest request) {
        boolean validIds = UuidV7.valid(request.getExternalId()) && UuidV7.valid(request.getUserId());
        boolean validAmount = request.getAmountMinor() > 0 && request.getAmountMinor() <= MAX_AMOUNT_MINOR;
        if (!validIds || !validAmount || !CURRENCY.equals(request.getCurrency())) {
            throw Status.INVALID_ARGUMENT.withDescription("UUIDv7 identifiers, positive amount, RUB required")
                .asRuntimeException();
        }
    }

    private static CreatePaymentRequest canonicalize(CreatePaymentRequest request) {
        return request.toBuilder()
            .setUserId(canonicalId(request.getUserId()))
            .setExternalId(canonicalId(request.getExternalId()))
            .build();
    }

    private static String canonicalId(String value) {
        return value.toLowerCase(Locale.ROOT);
    }

    private static void reply(StreamObserver<Payment> observer, Payment payment) {
        observer.onNext(payment);
        observer.onCompleted();
    }
}
