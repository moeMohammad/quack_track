package com.quacktrack.config;

import com.quacktrack.service.ProfileMediaStorageClient;
import java.net.URI;
import java.net.URISyntaxException;
import java.time.Duration;
import java.util.Optional;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.HttpStatus;
import org.springframework.web.server.ResponseStatusException;
import software.amazon.awssdk.auth.credentials.AwsBasicCredentials;
import software.amazon.awssdk.auth.credentials.StaticCredentialsProvider;
import software.amazon.awssdk.regions.Region;
import software.amazon.awssdk.services.s3.S3Client;
import software.amazon.awssdk.services.s3.S3Configuration;
import software.amazon.awssdk.services.s3.S3Configuration.Builder;
import software.amazon.awssdk.services.s3.model.DeleteObjectRequest;
import software.amazon.awssdk.services.s3.model.HeadObjectRequest;
import software.amazon.awssdk.services.s3.model.NoSuchKeyException;
import software.amazon.awssdk.services.s3.model.PutObjectRequest;
import software.amazon.awssdk.services.s3.model.S3Exception;
import software.amazon.awssdk.services.s3.presigner.S3Presigner;
import software.amazon.awssdk.services.s3.presigner.model.PutObjectPresignRequest;

@Configuration
public class ProfileMediaConfig {

    @Bean
    ProfileMediaStorageClient profileMediaStorageClient(ProfileMediaProperties properties) {
        ProfileMediaProperties.R2Properties r2 = properties.r2();
        if (r2 == null
                || r2.endpoint() == null
                || r2.bucket() == null
                || r2.accessKeyId() == null
                || r2.secretAccessKey() == null) {
            return new DisabledProfileMediaStorageClient();
        }

        AwsBasicCredentials credentials = AwsBasicCredentials.create(r2.accessKeyId(), r2.secretAccessKey());
        StaticCredentialsProvider credentialsProvider = StaticCredentialsProvider.create(credentials);
        URI endpoint = toUri(r2.endpoint());
        Region region = Region.of(r2.region());
        Builder s3Configuration = S3Configuration.builder().pathStyleAccessEnabled(true);

        S3Presigner presigner = S3Presigner.builder()
                .endpointOverride(endpoint)
                .region(region)
                .credentialsProvider(credentialsProvider)
                .serviceConfiguration(s3Configuration.build())
                .build();
        S3Client client = S3Client.builder()
                .endpointOverride(endpoint)
                .region(region)
                .credentialsProvider(credentialsProvider)
                .serviceConfiguration(s3Configuration.build())
                .build();
        return new R2ProfileMediaStorageClient(r2.bucket(), presigner, client);
    }

    private URI toUri(String endpoint) {
        try {
            return new URI(endpoint);
        } catch (URISyntaxException exception) {
            throw new IllegalStateException("Invalid PROFILE_MEDIA_R2_ENDPOINT", exception);
        }
    }

    private static final class DisabledProfileMediaStorageClient implements ProfileMediaStorageClient {
        @Override
        public URI createPresignedUploadUrl(String objectKey, String contentType, Duration expiry) {
            throw new ResponseStatusException(HttpStatus.SERVICE_UNAVAILABLE, "Profile media uploads are not configured");
        }

        @Override
        public Optional<ProfileMediaStorageClient.ObjectMetadata> objectMetadata(String objectKey) {
            throw new ResponseStatusException(HttpStatus.SERVICE_UNAVAILABLE, "Profile media uploads are not configured");
        }

        @Override
        public void deleteObject(String objectKey) {
            throw new ResponseStatusException(HttpStatus.SERVICE_UNAVAILABLE, "Profile media uploads are not configured");
        }
    }

    private static final class R2ProfileMediaStorageClient implements ProfileMediaStorageClient {
        private final String bucket;
        private final S3Presigner presigner;
        private final S3Client client;

        private R2ProfileMediaStorageClient(String bucket, S3Presigner presigner, S3Client client) {
            this.bucket = bucket;
            this.presigner = presigner;
            this.client = client;
        }

        @Override
        public URI createPresignedUploadUrl(String objectKey, String contentType, Duration expiry) {
            PutObjectRequest request = PutObjectRequest.builder()
                    .bucket(bucket)
                    .key(objectKey)
                    .contentType(contentType)
                    .build();
            try {
                return presigner.presignPutObject(
                        PutObjectPresignRequest.builder()
                                .signatureDuration(expiry)
                                .putObjectRequest(request)
                                .build()
                ).url().toURI();
            } catch (URISyntaxException exception) {
                throw new IllegalStateException("Generated an invalid presigned upload URL", exception);
            }
        }

        @Override
        public Optional<ProfileMediaStorageClient.ObjectMetadata> objectMetadata(String objectKey) {
            try {
                var response = client.headObject(HeadObjectRequest.builder()
                        .bucket(bucket)
                        .key(objectKey)
                        .build());
                return Optional.of(new ProfileMediaStorageClient.ObjectMetadata(
                        response.contentType(),
                        response.contentLength()
                ));
            } catch (NoSuchKeyException exception) {
                return Optional.empty();
            } catch (S3Exception exception) {
                if (exception.statusCode() == HttpStatus.NOT_FOUND.value()) {
                    return Optional.empty();
                }
                throw exception;
            }
        }

        @Override
        public void deleteObject(String objectKey) {
            client.deleteObject(DeleteObjectRequest.builder()
                    .bucket(bucket)
                    .key(objectKey)
                    .build());
        }
    }
}
