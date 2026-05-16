package com.quacktrack.service;

class EmailTemplates {

    private static final String DUCK_LOGO =
            "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"52\" height=\"52\" viewBox=\"0 0 32 32\" fill=\"none\">"
            + "<ellipse cx=\"17\" cy=\"22\" rx=\"11\" ry=\"6\" fill=\"#f5b342\"/>"
            + "<circle cx=\"11\" cy=\"11\" r=\"6.5\" fill=\"#f5b342\"/>"
            + "<path d=\"M16 10.5h6.5c0.9 0 1.3 1 0.7 1.7l-1.3 1.5c-0.5 0.6-1.2 0.9-1.9 0.9H16V10.5z\" fill=\"#f5a623\"/>"
            + "<circle cx=\"12\" cy=\"9.5\" r=\"1.3\" fill=\"#ffffff\"/>"
            + "<circle cx=\"12.2\" cy=\"9.6\" r=\"0.7\" fill=\"#0f1419\"/>"
            + "</svg>";

    static final String ICON_VERIFY =
            "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"64\" height=\"64\" viewBox=\"0 0 64 64\" fill=\"none\">"
            + "<circle cx=\"32\" cy=\"32\" r=\"32\" fill=\"#14291a\"/>"
            + "<path d=\"M20 32l10 10 16-18\" stroke=\"#4ade80\" stroke-width=\"3.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\" fill=\"none\"/>"
            + "</svg>";

    static final String ICON_RESET =
            "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"64\" height=\"64\" viewBox=\"0 0 64 64\" fill=\"none\">"
            + "<circle cx=\"32\" cy=\"32\" r=\"32\" fill=\"#11243a\"/>"
            + "<rect x=\"22\" y=\"30\" width=\"20\" height=\"16\" rx=\"3\" fill=\"#60a5fa\"/>"
            + "<path d=\"M26 30v-6a6 6 0 0 1 12 0v6\" stroke=\"#60a5fa\" stroke-width=\"2.5\" stroke-linecap=\"round\" fill=\"none\"/>"
            + "<circle cx=\"32\" cy=\"38\" r=\"2.5\" fill=\"#11243a\"/>"
            + "</svg>";

    static final String ICON_WARNING =
            "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"64\" height=\"64\" viewBox=\"0 0 64 64\" fill=\"none\">"
            + "<circle cx=\"32\" cy=\"32\" r=\"32\" fill=\"#2e2008\"/>"
            + "<path d=\"M32 20v16\" stroke=\"#f5b342\" stroke-width=\"3.5\" stroke-linecap=\"round\"/>"
            + "<circle cx=\"32\" cy=\"44\" r=\"2.5\" fill=\"#f5b342\"/>"
            + "</svg>";

    static final String ICON_SUSPENSION =
            "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"64\" height=\"64\" viewBox=\"0 0 64 64\" fill=\"none\">"
            + "<circle cx=\"32\" cy=\"32\" r=\"32\" fill=\"#2e1408\"/>"
            + "<rect x=\"22\" y=\"20\" width=\"7\" height=\"24\" rx=\"3\" fill=\"#f97316\"/>"
            + "<rect x=\"35\" y=\"20\" width=\"7\" height=\"24\" rx=\"3\" fill=\"#f97316\"/>"
            + "</svg>";

    static final String ICON_BAN =
            "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"64\" height=\"64\" viewBox=\"0 0 64 64\" fill=\"none\">"
            + "<circle cx=\"32\" cy=\"32\" r=\"32\" fill=\"#2e0808\"/>"
            + "<path d=\"M20 20l24 24M44 20L20 44\" stroke=\"#ef4444\" stroke-width=\"3.5\" stroke-linecap=\"round\"/>"
            + "</svg>";

    static String button(String url, String label) {
        return "<table cellpadding=\"0\" cellspacing=\"0\" border=\"0\" style=\"margin:24px 0 8px;\">"
                + "<tr><td align=\"center\" style=\"border-radius:8px;background-color:#f5b342;\">"
                + "<a href=\"" + url + "\" style=\"display:inline-block;padding:14px 32px;"
                + "font-family:Arial,Helvetica,sans-serif;font-size:15px;font-weight:700;"
                + "color:#0f1419;text-decoration:none;border-radius:8px;\">" + label + "</a>"
                + "</td></tr></table>";
    }

    static String infoBox(String label, String value) {
        return "<table cellpadding=\"0\" cellspacing=\"0\" border=\"0\" width=\"100%\" style=\"margin:12px 0;\">"
                + "<tr><td style=\"background-color:#202833;border-radius:8px;"
                + "border-left:3px solid #f5b342;padding:14px 18px;\">"
                + "<p style=\"margin:0 0 4px;font-family:Arial,Helvetica,sans-serif;font-size:11px;"
                + "color:#8a96a8;text-transform:uppercase;letter-spacing:0.8px;\">" + label + "</p>"
                + "<p style=\"margin:0;font-family:Arial,Helvetica,sans-serif;font-size:15px;"
                + "color:#e8edf3;\">" + value + "</p>"
                + "</td></tr></table>";
    }

    static String paragraph(String text) {
        return "<p style=\"margin:0 0 16px;font-family:Arial,Helvetica,sans-serif;font-size:15px;"
                + "line-height:1.7;color:#e8edf3;\">" + text + "</p>";
    }

    static String mutedParagraph(String text) {
        return "<p style=\"margin:24px 0 0;font-family:Arial,Helvetica,sans-serif;font-size:13px;"
                + "line-height:1.6;color:#8a96a8;\">" + text + "</p>";
    }

    static String warningDots(int count) {
        int max = 5;
        StringBuilder sb = new StringBuilder();
        sb.append("<table cellpadding=\"0\" cellspacing=\"0\" border=\"0\" width=\"100%\" style=\"margin:12px 0;\">")
                .append("<tr><td style=\"background-color:#202833;border-radius:8px;padding:14px 18px;\">")
                .append("<p style=\"margin:0 0 10px;font-family:Arial,Helvetica,sans-serif;font-size:11px;")
                .append("color:#8a96a8;text-transform:uppercase;letter-spacing:0.8px;\">Warning Count</p>")
                .append("<table cellpadding=\"0\" cellspacing=\"0\" border=\"0\"><tr>");

        for (int i = 1; i <= max; i++) {
            String bg = i <= count ? "#f5b342" : "#2a3240";
            sb.append("<td width=\"14\" height=\"14\" style=\"width:14px;height:14px;border-radius:50%;")
                    .append("background-color:").append(bg).append(";font-size:1px;line-height:1px;\">")
                    .append("&nbsp;</td>");
            if (i < max) {
                sb.append("<td width=\"8\" style=\"width:8px;\"></td>");
            }
        }

        sb.append("</tr></table>")
                .append("<p style=\"margin:10px 0 0;font-family:Arial,Helvetica,sans-serif;font-size:13px;")
                .append("color:#e8edf3;\">")
                .append("<strong style=\"color:#f5b342;\">").append(count).append("</strong>")
                .append(" of <strong>").append(max).append("</strong> warnings received</p>")
                .append("</td></tr></table>");
        return sb.toString();
    }

    static String wrap(String iconSvg, String heading, String bodyHtml) {
        return "<!DOCTYPE html>\n"
                + "<html lang=\"en\">\n"
                + "<head>\n"
                + "  <meta charset=\"UTF-8\">\n"
                + "  <meta name=\"viewport\" content=\"width=device-width, initial-scale=1.0\">\n"
                + "  <meta name=\"color-scheme\" content=\"dark\">\n"
                + "  <meta name=\"supported-color-schemes\" content=\"dark\">\n"
                + "  <title>QuackTrack</title>\n"
                + "</head>\n"
                + "<body style=\"margin:0;padding:0;background-color:#0a0e14;\">\n"

                + "<table width=\"100%\" cellpadding=\"0\" cellspacing=\"0\" border=\"0\""
                + " style=\"background-color:#0a0e14;\">\n"
                + "  <tr><td align=\"center\" style=\"padding:40px 20px;\">\n"
                + "    <table cellpadding=\"0\" cellspacing=\"0\" border=\"0\""
                + " style=\"max-width:600px;width:100%;\">\n"

                // Header: centered logo lockup
                + "      <tr><td align=\"center\" style=\"background-color:#0f1419;padding:28px 36px 24px;"
                + "border-radius:14px 14px 0 0;border-bottom:2px solid #f5b342;\">\n"
                + "        <table cellpadding=\"0\" cellspacing=\"0\" border=\"0\" align=\"center\"><tr>\n"
                + "          <td style=\"vertical-align:middle;padding-right:12px;line-height:0;\">" + DUCK_LOGO + "</td>\n"
                + "          <td style=\"vertical-align:middle;\">"
                + "<span style=\"font-family:Arial,Helvetica,sans-serif;font-size:26px;"
                + "font-weight:700;color:#f5b342;letter-spacing:-0.5px;\">QuackTrack</span></td>\n"
                + "        </tr></table>\n"
                + "      </td></tr>\n"

                // Banner: icon + heading
                + "      <tr><td style=\"background-color:#151b23;padding:36px 36px 28px;"
                + "text-align:center;border-bottom:1px solid #242c38;\">\n"
                + "        " + iconSvg + "\n"
                + "        <h1 style=\"margin:20px 0 0;font-family:Arial,Helvetica,sans-serif;"
                + "font-size:22px;font-weight:700;color:#e8edf3;letter-spacing:-0.3px;\">"
                + heading + "</h1>\n"
                + "      </td></tr>\n"

                // Body
                + "      <tr><td style=\"background-color:#1a2029;padding:32px 36px;\">\n"
                + "        " + bodyHtml + "\n"
                + "      </td></tr>\n"

                // Footer
                + "      <tr><td style=\"background-color:#0f1419;padding:20px 36px;"
                + "text-align:center;border-top:1px solid #242c38;border-radius:0 0 14px 14px;\">\n"
                + "        <p style=\"margin:0;font-family:Arial,Helvetica,sans-serif;"
                + "font-size:12px;color:#5a6578;line-height:1.6;\">This email was sent by QuackTrack"
                + " &bull; Do not reply to this email</p>\n"
                + "      </td></tr>\n"

                + "    </table>\n"
                + "  </td></tr>\n"
                + "</table>\n"
                + "</body>\n"
                + "</html>";
    }
}
