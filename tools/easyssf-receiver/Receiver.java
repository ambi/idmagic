import com.sun.net.httpserver.HttpServer;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Map;
import java.util.concurrent.BlockingQueue;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.TimeUnit;
import org.easyssf.core.event.SsfEventTypes;
import org.easyssf.core.stream.SsfStreamConfiguration;
import org.easyssf.receiver.event.SsfEventHandler;
import org.easyssf.receiver.http.JdkSsfHttpClient;
import org.easyssf.receiver.http.SsfHttpClient;
import org.easyssf.receiver.push.SsfPushHandler;
import org.easyssf.receiver.push.SsfPushResponse;
import org.easyssf.receiver.set.InMemorySsfJtiDedupStore;
import org.easyssf.receiver.set.NimbusSsfSetVerifier;
import org.easyssf.receiver.set.SsfSetProcessor;
import org.easyssf.receiver.stream.SsfReceiverStream;
import org.easyssf.receiver.stream.SsfStreamClient;
import org.easyssf.receiver.stream.SsfStreamRegistrar;
import org.easyssf.receiver.stream.SsfStreamVerification;
import org.easyssf.receiver.transmitter.ClientCredentialsSsfTransmitterTokenProvider;
import org.easyssf.receiver.transmitter.SsfTransmitterMetadataResolver;

/**
 * IdMagic へ接続する easyssf の受信側。mise run test-easyssf から、発行者、client_id、シークレットを引数にして動かす。
 * 段階を一行ずつ標準出力へ書き、呼び出し側が順序と値を確かめる。手順は docs/development/easyssf.md が定める。
 */
public class Receiver {

    static final String AUTHORIZATION = "Bearer easyssf-push-secret";

    /** 受け取ったイベントを「種類 主体の発行者 主体 内容」の一行にする。発行者を持たない主体は - とする。 */
    static String describe(String type, Map<String, Object> subject, Map<String, Object> event) {
        Object detail = "-";
        if (event.get("reason_admin") instanceof Map<?, ?> reason) {
            detail = reason.get("en");
        }
        else if (event.containsKey("status")) {
            detail = event.get("status");
        }
        else if (event.containsKey("audit_event_id")) {
            detail = event.get("audit_event_id");
        }
        Object id = subject.containsKey("sub") ? subject.get("sub") : subject.get("id");
        return "RECEIVED " + type + " " + subject.getOrDefault("iss", "-") + " " + id + " " + detail;
    }

    public static void main(String[] args) throws Exception {
        String issuer = args[0];
        SsfHttpClient http = new JdkSsfHttpClient();
        SsfTransmitterMetadataResolver metadata = new SsfTransmitterMetadataResolver(issuer, null, http);
        NimbusSsfSetVerifier verifier = new NimbusSsfSetVerifier(issuer, () -> metadata.resolve().jwksUri().toString(), http);
        verifier.setExpectedAudience(args[1]);

        BlockingQueue<String> verified = new LinkedBlockingQueue<>();
        SsfEventHandler handler = (context) -> context.eventToken().events().forEach((type, event) -> {
            if (type.equals(SsfEventTypes.SSF_STREAM_VERIFICATION)) {
                verified.add("VERIFIED");
                return;
            }
            System.out.println(describe(type, context.eventToken().subjectId(), context.eventFor(type)));
        });
        SsfReceiverStream stream = new SsfReceiverStream();
        SsfStreamVerification verification = new SsfStreamVerification();
        verification.setStreamId(stream::getStreamId);
        verification.setRejectUnrequestedState(true);
        SsfSetProcessor processor = new SsfSetProcessor(verifier, new InMemorySsfJtiDedupStore(100), List.of(handler));
        processor.setStreamVerification(verification);
        SsfPushHandler push = new SsfPushHandler(processor, AUTHORIZATION);

        HttpServer server = HttpServer.create(new InetSocketAddress(InetAddress.getByName("127.0.0.1"), 0), 0);
        server.createContext("/ssf/push", (exchange) -> {
            SsfPushResponse response = push.handle(exchange.getRequestHeaders().getFirst("Authorization"), exchange.getRequestBody().readAllBytes());
            byte[] body = response.body() == null ? new byte[0] : response.body().getBytes(StandardCharsets.UTF_8);
            if (!response.isAccepted()) {
                System.err.println("refused: " + response.status() + " " + response.body());
            }
            exchange.getResponseHeaders().set("Content-Type", "application/json");
            exchange.sendResponseHeaders(response.status(), body.length == 0 ? -1 : body.length);
            exchange.getResponseBody().write(body);
            exchange.close();
        });
        server.start();
        System.out.println("LISTENING 127.0.0.1:" + server.getAddress().getPort());

        ClientCredentialsSsfTransmitterTokenProvider tokens =
            new ClientCredentialsSsfTransmitterTokenProvider(http, URI.create(issuer + "/token"), args[1], args[2]);
        tokens.setScopes(List.of("ssf.read", "ssf.manage"));
        SsfStreamClient client = new SsfStreamClient(http, tokens, metadata);
        SsfStreamConfiguration desired = SsfStreamConfiguration.push(URI.create("https://receiver.example/ssf/push"), AUTHORIZATION,
            List.of("CaepSessionRevoked", "RiscAccountDisabled", "RiscAccountEnabled", "RiscAccountPurged", "CaepCredentialChange"), "easyssf");
        String streamId = SsfStreamRegistrar.forManagedStream(client, stream, desired).register().streamId();
        System.out.println("REGISTERED " + streamId);

        verification.requestVerification(client, streamId);
        String answer = verified.poll(20, TimeUnit.SECONDS);
        if (answer == null || verification.isPending()) {
            throw new IllegalStateException("the verification event did not carry the requested state");
        }
        System.out.println(answer);

        client.updateStatus(streamId, "paused", "maintenance");
        if (!"paused".equals(client.getStatus(streamId).status())) {
            throw new IllegalStateException("status is " + client.getStatus(streamId));
        }
        System.out.println("PAUSED");
        BufferedReader commands = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
        commands.readLine();
        // 再開の前にこの行を書く。一時停止の間に届いたイベントは、この行より前に現れる。
        System.out.println("RESUMING");
        client.updateStatus(streamId, "enabled", null);
        // 呼び出し側は、届いたイベントを確かめ終えてから次の行を送る。
        commands.readLine();

        client.deleteStream(streamId);
        if (!client.getStreams().isEmpty()) {
            throw new IllegalStateException("the stream survived its deletion");
        }
        System.out.println("DELETED");
        server.stop(0);
    }

}
