package org.yaml.snakeyaml.oracle;

import java.io.StringReader;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.util.ArrayList;
import java.util.List;

import org.yaml.snakeyaml.LoaderOptions;
import org.yaml.snakeyaml.Yaml;
import org.yaml.snakeyaml.nodes.MappingNode;
import org.yaml.snakeyaml.nodes.Node;
import org.yaml.snakeyaml.nodes.NodeTuple;
import org.yaml.snakeyaml.nodes.ScalarNode;
import org.yaml.snakeyaml.nodes.SequenceNode;
import org.yaml.snakeyaml.reader.StreamReader;
import org.yaml.snakeyaml.scanner.ScannerImpl;
import org.yaml.snakeyaml.tokens.AnchorToken;
import org.yaml.snakeyaml.tokens.ScalarToken;
import org.yaml.snakeyaml.tokens.TagToken;
import org.yaml.snakeyaml.tokens.TagTuple;
import org.yaml.snakeyaml.tokens.Token;

public final class OracleCli {

  public static void main(String[] args) throws Exception {
    Args cfg = Args.parse(args);

    // Batch mode: --input is a directory, generate golden files for all .yaml files
    if (cfg.batch) {
      batchGenerate(cfg);
      return;
    }

    String yaml = Files.readString(cfg.input, StandardCharsets.UTF_8);

    String out;
    switch (cfg.mode) {
      case "token":
        out = dumpToken(yaml);
        break;
      case "ast":
        out = dumpAst(yaml);
        break;
      default:
        throw new IllegalArgumentException("unsupported mode: " + cfg.mode);
    }

    if (cfg.output == null) {
      System.out.print(out);
    } else {
      Files.createDirectories(cfg.output.getParent());
      Files.writeString(cfg.output, out, StandardCharsets.UTF_8);
    }
  }

  private static void batchGenerate(Args cfg) throws Exception {
    Path inputDir = cfg.input;
    Path outputDir = cfg.output;
    Files.createDirectories(outputDir);

    List<Path> yamlFiles = new ArrayList<>();
    Files.walk(inputDir).filter(p -> p.toString().endsWith(".yaml")).forEach(yamlFiles::add);
    java.util.Collections.sort(yamlFiles);

    int tokenOk = 0, tokenFail = 0, astOk = 0, astFail = 0;
    for (Path yamlFile : yamlFiles) {
      Path rel = inputDir.relativize(yamlFile);
      String baseName = rel.toString().replace(".yaml", "");
      String yaml;
      try {
        yaml = Files.readString(yamlFile, StandardCharsets.UTF_8);
      } catch (Exception e) {
        continue;
      }

      // Token golden
      try {
        String tokenOut = dumpToken(yaml);
        Path tokenFile = outputDir.resolve(baseName + ".token");
        Files.createDirectories(tokenFile.getParent());
        Files.writeString(tokenFile, tokenOut, StandardCharsets.UTF_8);
        tokenOk++;
      } catch (Throwable e) {
        Path errFile = outputDir.resolve(baseName + ".token.err");
        Files.createDirectories(errFile.getParent());
        String msg = e.getMessage() != null ? e.getMessage() : e.getClass().getName();
        Files.writeString(errFile, msg, StandardCharsets.UTF_8);
        tokenFail++;
      }

      // AST golden
      try {
        String astOut = dumpAst(yaml);
        Path astFile = outputDir.resolve(baseName + ".ast");
        Files.createDirectories(astFile.getParent());
        Files.writeString(astFile, astOut, StandardCharsets.UTF_8);
        astOk++;
      } catch (Throwable e) {
        Path errFile = outputDir.resolve(baseName + ".ast.err");
        Files.createDirectories(errFile.getParent());
        String msg = e.getMessage() != null ? e.getMessage() : e.getClass().getName();
        Files.writeString(errFile, msg, StandardCharsets.UTF_8);
        astFail++;
      }
    }
    System.out.println("batch done: token=" + tokenOk + "/" + (tokenOk+tokenFail)
        + " ast=" + astOk + "/" + (astOk+astFail) + " total_files=" + yamlFiles.size());
  }

  private static String dumpToken(String yaml) {
    LoaderOptions options = new LoaderOptions();
    ScannerImpl scanner = new ScannerImpl(new StreamReader(yaml), options);

    StringBuilder sb = new StringBuilder();
    int index = 0;
    while (scanner.checkToken()) {
      Token token = scanner.getToken();
      sb.append(formatToken(index, token)).append(System.lineSeparator());
      if (token.getTokenId() == Token.ID.StreamEnd) {
        break;
      }
      index++;
    }
    return sb.toString();
  }

  private static String formatToken(int index, Token token) {
    int startLine = token.getStartMark().getLine() + 1;
    int startCol = token.getStartMark().getColumn() + 1;
    int endLine = token.getEndMark().getLine() + 1;
    int endCol = token.getEndMark().getColumn() + 1;

    StringBuilder sb = new StringBuilder();
    sb.append(String.format("[%02d] %-16s", index, token.getTokenId()));
    sb.append(" ").append(token.getClass().getSimpleName());
    sb.append(" @ ").append(startLine).append(":").append(startCol)
        .append(" -> ").append(endLine).append(":").append(endCol);

    if (token instanceof ScalarToken) {
      ScalarToken scalar = (ScalarToken) token;
      sb.append(" value=").append(scalar.getValue());
    } else if (token instanceof TagToken) {
      TagTuple tuple = ((TagToken) token).getValue();
      sb.append(" handle=").append(tuple.getHandle())
          .append(" suffix=").append(tuple.getSuffix());
    } else if (token instanceof AnchorToken) {
      sb.append(" value=").append(((AnchorToken) token).getValue());
    }
    return sb.toString();
  }

  private static String dumpAst(String yaml) {
    Yaml parser = new Yaml(new LoaderOptions());
    List<String> lines = new ArrayList<>();
    for (Node root : parser.composeAll(new StringReader(yaml))) {
      dumpNode(root, "root", lines);
    }
    return String.join(System.lineSeparator(), lines) + System.lineSeparator();
  }

  private static void dumpNode(Node node, String path, List<String> lines) {
    lines.add(path + " => " + node.getNodeId() + " tag=" + node.getTag());

    if (node instanceof ScalarNode) {
      ScalarNode scalar = (ScalarNode) node;
      lines.add(path + ".value=" + scalar.getValue());
      return;
    }

    if (node instanceof SequenceNode) {
      SequenceNode sequence = (SequenceNode) node;
      for (int i = 0; i < sequence.getValue().size(); i++) {
        dumpNode(sequence.getValue().get(i), path + "[" + i + "]", lines);
      }
      return;
    }

    if (node instanceof MappingNode) {
      MappingNode mapping = (MappingNode) node;
      for (int i = 0; i < mapping.getValue().size(); i++) {
        NodeTuple tuple = mapping.getValue().get(i);
        String base = path + "{" + i + "}";
        dumpNode(tuple.getKeyNode(), base + ".key", lines);
        dumpNode(tuple.getValueNode(), base + ".value", lines);
      }
    }
  }

  private static final class Args {
    private final String mode;
    private final Path input;
    private final Path output;
    private final boolean batch;

    private Args(String mode, Path input, Path output, boolean batch) {
      this.mode = mode;
      this.input = input;
      this.output = output;
      this.batch = batch;
    }

    static Args parse(String[] args) {
      String mode = null;
      Path input = null;
      Path output = null;
      boolean batch = false;

      for (int i = 0; i < args.length; i++) {
        String arg = args[i];
        if ("--mode".equals(arg)) {
          mode = requireValue(args, ++i, "--mode");
        } else if ("--input".equals(arg)) {
          input = Paths.get(requireValue(args, ++i, "--input"));
        } else if ("--output".equals(arg)) {
          output = Paths.get(requireValue(args, ++i, "--output"));
        } else if ("--batch".equals(arg)) {
          batch = true;
        } else {
          throw new IllegalArgumentException("unknown argument: " + arg);
        }
      }

      if (batch) {
        if (input == null || !Files.isDirectory(input)) {
          throw new IllegalArgumentException("--batch requires --input to be a directory");
        }
        if (output == null) {
          throw new IllegalArgumentException("--batch requires --output directory");
        }
        return new Args(mode != null ? mode : "both", input, output, true);
      }

      if (mode == null || (!"token".equals(mode) && !"ast".equals(mode))) {
        throw new IllegalArgumentException("--mode must be token|ast");
      }
      if (input == null || !Files.isRegularFile(input)) {
        throw new IllegalArgumentException("--input must be an existing file");
      }
      return new Args(mode, input, output, false);
    }

    private static String requireValue(String[] args, int idx, String flag) {
      if (idx >= args.length) {
        throw new IllegalArgumentException("missing value for " + flag);
      }
      return args[idx];
    }
  }
}
