package courses.igoroutine.billing.antifraud;

import java.util.Locale;
import java.util.SplittableRandom;

public final class Training {
    public static final long SEED = 424242;
    public static final String VERSION = "synthetic-logreg-v1";
    public record Sample(double amount, double velocity, int fraud) {}
    public record Metrics(double logLoss, double accuracy, int tp, int fp, int tn, int fn) {}

    public static Sample[] samples(long seed, int size) {
        SplittableRandom random = new SplittableRandom(seed);
        Sample[] samples = new Sample[size];
        for (int i=0;i<size;i++) {
            long amount = Math.max(1, Math.round(Math.expm1(random.nextDouble()*Math.log1p(100000.0))*100));
            int recent = random.nextInt(11);
            double a = LogisticModel.amountFeature(amount), v = LogisticModel.velocityFeature(recent);
            double probability = LogisticModel.sigmoid(-8 + 11*a + 4*v);
            samples[i] = new Sample(a,v,random.nextDouble()<probability ? 1 : 0);
        }
        return samples;
    }
    public static LogisticModel train() {
        Sample[] data = samples(SEED,5000);
        double bias=0,amount=0,velocity=0;
        for(int epoch=0;epoch<4000;epoch++) {
            double db=0,da=0,dv=0;
            for(Sample s:data) {
                double error=LogisticModel.sigmoid(bias+amount*s.amount+velocity*s.velocity)-s.fraud;
                db+=error;da+=error*s.amount;dv+=error*s.velocity;
            }
            bias-=0.5*db/data.length;
            amount-=0.5*(da/data.length+0.0001*amount);
            velocity-=0.5*(dv/data.length+0.0001*velocity);
        }
        return new LogisticModel(VERSION,bias,amount,velocity,0.8);
    }
    public static Metrics evaluate(LogisticModel model, Sample[] data) {
        double loss=0; int correct=0,tp=0,fp=0,tn=0,fn=0;
        for(Sample s:data) {
            double p=LogisticModel.sigmoid(model.bias()+model.amountWeight()*s.amount+model.velocityWeight()*s.velocity);
            loss-=s.fraud*Math.log(Math.max(1e-15,p))+(1-s.fraud)*Math.log(Math.max(1e-15,1-p));
            boolean positive=p>=model.threshold();if(positive==(s.fraud==1))correct++;
            if(positive){if(s.fraud==1)tp++;else fp++;}else{if(s.fraud==1)fn++;else tn++;}
        }
        return new Metrics(loss/data.length,correct/(double)data.length,tp,fp,tn,fn);
    }
    public static void main(String[] args) {
        LogisticModel m=train(); Metrics metrics=evaluate(m,samples(SEED+1,2000));
        System.out.printf(Locale.ROOT,"version=%s%nseed=%d%nbias=%.12f%namount_weight=%.12f%nvelocity_weight=%.12f%nthreshold=%.1f%n",m.version(),SEED,m.bias(),m.amountWeight(),m.velocityWeight(),m.threshold());
        System.out.println("# independent holdout: "+metrics);
    }
    private Training() {}
}
