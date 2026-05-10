package com.quacktrack.service;

import com.quacktrack.config.SeoProperties;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.entity.enums.MediaVariant;
import com.quacktrack.repository.MediaRepository;
import com.quacktrack.repository.UserRepository;
import java.io.StringWriter;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.text.Normalizer;
import java.time.OffsetDateTime;
import java.time.format.DateTimeFormatter;
import java.util.List;
import java.util.Locale;
import javax.xml.XMLConstants;
import javax.xml.parsers.DocumentBuilderFactory;
import javax.xml.parsers.ParserConfigurationException;
import javax.xml.transform.OutputKeys;
import javax.xml.transform.TransformerException;
import javax.xml.transform.TransformerFactory;
import javax.xml.transform.dom.DOMSource;
import javax.xml.transform.stream.StreamResult;
import org.springframework.cache.annotation.Cacheable;
import org.springframework.data.domain.PageRequest;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.web.server.ResponseStatusException;
import org.w3c.dom.Document;
import org.w3c.dom.Element;

@Service
public class SeoSitemapService {

    private static final String SITEMAP_NAMESPACE = "http://www.sitemaps.org/schemas/sitemap/0.9";

    private final MediaRepository mediaRepository;
    private final UserRepository userRepository;
    private final SeoProperties seoProperties;

    public SeoSitemapService(
            MediaRepository mediaRepository,
            UserRepository userRepository,
            SeoProperties seoProperties
    ) {
        this.mediaRepository = mediaRepository;
        this.userRepository = userRepository;
        this.seoProperties = seoProperties;
    }

    @Cacheable("seoRobots")
    public String robotsTxt() {
        return """
                User-agent: *
                Allow: /
                Disallow: /settings/
                Disallow: /api/
                Disallow: /private/
                Disallow: /search?*
                Sitemap: %s/sitemap_index.xml
                """.formatted(seoProperties.siteUrl());
    }

    @Cacheable("seoSitemapIndex")
    public String sitemapIndex() {
        Document document = sitemapDocument("sitemapindex");
        Element root = document.getDocumentElement();

        appendPaginatedSitemaps(root, "sitemap_movies", mediaRepository.countByMediaType(MediaKind.movie));
        appendPaginatedSitemaps(root, "sitemap_tv", mediaRepository.countByMediaType(MediaKind.tv));
        appendPaginatedSitemaps(root, "sitemap_users", userRepository.countIndexableProfiles());

        return toXml(document);
    }

    @Cacheable(value = "seoMediaSitemaps", key = "#kind.name() + ':' + #page")
    public String mediaSitemap(MediaKind kind, int page) {
        assertValidPage(page);
        Document document = sitemapDocument("urlset");
        Element root = document.getDocumentElement();
        List<MediaEntity> media = mediaRepository.findByMediaTypeOrderByUpdatedAtDesc(
                kind,
                PageRequest.of(page - 1, seoProperties.sitemapPageSize())
        );

        for (MediaEntity item : media) {
            String path = mediaPath(kind, item);
            appendUrl(root, path, item.getUpdatedAt(), "weekly", "0.8");
        }

        return toXml(document);
    }

    @Cacheable(value = "seoUserSitemaps", key = "#page")
    public String userSitemap(int page) {
        assertValidPage(page);
        Document document = sitemapDocument("urlset");
        Element root = document.getDocumentElement();
        List<UserEntity> users = userRepository.findIndexableProfilesOrderByUpdatedAtDesc(
                PageRequest.of(page - 1, seoProperties.sitemapPageSize())
        );

        for (UserEntity user : users) {
            appendUrl(root, "/user/" + encodePathSegment(user.getUsername()), user.getUpdatedAt(), "weekly", "0.6");
        }

        return toXml(document);
    }

    private void appendPaginatedSitemaps(Element root, String filePrefix, long itemCount) {
        if (itemCount <= 0) {
            return;
        }
        int pages = Math.max(1, (int) Math.ceil((double) itemCount / seoProperties.sitemapPageSize()));
        for (int page = 1; page <= pages; page++) {
            Element sitemap = appendElement(root, "sitemap");
            appendText(sitemap, "loc", seoProperties.siteUrl() + "/" + filePrefix + "_" + page + ".xml");
        }
    }

    private void appendUrl(Element root, String path, OffsetDateTime lastModified, String changeFrequency, String priority) {
        Element url = appendElement(root, "url");
        appendText(url, "loc", absoluteUrl(path));
        if (lastModified != null) {
            appendText(url, "lastmod", DateTimeFormatter.ISO_OFFSET_DATE_TIME.format(lastModified));
        }
        appendText(url, "changefreq", changeFrequency);
        appendText(url, "priority", priority);
    }

    private Document sitemapDocument(String rootName) {
        try {
            Document document = DocumentBuilderFactory.newInstance().newDocumentBuilder().newDocument();
            Element root = document.createElementNS(SITEMAP_NAMESPACE, rootName);
            document.appendChild(root);
            return document;
        } catch (ParserConfigurationException exception) {
            throw new IllegalStateException("Could not create sitemap XML document", exception);
        }
    }

    private Element appendElement(Element parent, String name) {
        Element element = parent.getOwnerDocument().createElement(name);
        parent.appendChild(element);
        return element;
    }

    private void appendText(Element parent, String name, String value) {
        Element element = appendElement(parent, name);
        element.appendChild(parent.getOwnerDocument().createTextNode(value));
    }

    private String toXml(Document document) {
        try {
            TransformerFactory factory = TransformerFactory.newInstance();
            factory.setFeature(XMLConstants.FEATURE_SECURE_PROCESSING, true);
            var transformer = factory.newTransformer();
            transformer.setOutputProperty(OutputKeys.ENCODING, StandardCharsets.UTF_8.name());
            transformer.setOutputProperty(OutputKeys.INDENT, "no");

            StringWriter writer = new StringWriter();
            transformer.transform(new DOMSource(document), new StreamResult(writer));
            return writer.toString();
        } catch (TransformerException exception) {
            throw new IllegalStateException("Could not serialize sitemap XML", exception);
        }
    }

    private void assertValidPage(int page) {
        if (page < 1) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Sitemap pages are one-based");
        }
    }

    private String absoluteUrl(String path) {
        return seoProperties.siteUrl() + (path.startsWith("/") ? path : "/" + path);
    }

    private String mediaPath(MediaKind kind, MediaEntity item) {
        String title = item.getTitle();
        String pathTitle = title;
        if (kind == MediaKind.tv && item.getMediaVariant() == MediaVariant.specials) {
            pathTitle = parentTitle(title);
        }
        String path = "/" + kind.name() + "/" + item.getTmdbId() + "-" + slugify(pathTitle);
        return kind == MediaKind.tv && item.getMediaVariant() == MediaVariant.specials
                ? path + "/specials"
                : path;
    }

    private String parentTitle(String title) {
        if (title == null) {
            return "";
        }
        String suffix = ": Specials";
        return title.endsWith(suffix) ? title.substring(0, title.length() - suffix.length()) : title;
    }

    private String encodePathSegment(String value) {
        return URLEncoder.encode(value, StandardCharsets.UTF_8).replace("+", "%20");
    }

    private String slugify(String value) {
        String normalized = Normalizer.normalize(value == null ? "" : value, Normalizer.Form.NFD)
                .replaceAll("\\p{M}+", "")
                .replace("&", " and ")
                .toLowerCase(Locale.ROOT)
                .replaceAll("[^a-z0-9]+", "-")
                .replaceAll("^-+|-+$", "")
                .replaceAll("-{2,}", "-");
        return normalized.isBlank() ? "untitled" : normalized;
    }
}
