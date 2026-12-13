Structural Intelligence in the Open World: A Comprehensive Study of Generalized Category Discovery for Software Repositories and Structured Text

The rapid expansion of the digital commons, particularly within open-source ecosystems like GitHub, has necessitated a fundamental shift in how machine learning systems categorize and interpret information. Traditional classification frameworks, predicated on a closed-world assumption where the set of possible categories is fixed and known during training, are increasingly inadequate for the dynamic nature of real-world data. In these environments, new concepts, libraries, vulnerabilities, and project types emerge continuously. Generalized Category Discovery (GCD) has therefore emerged as a pivotal research area, challenging models to simultaneously classify known categories and discover novel ones within unlabeled datasets.\[1, 2, 3, 4\] When applied to text resources with predictable structures—such as software repositories—the discovery process transitions from a purely lexical task to a multi-modal structural analysis, leveraging hierarchies, dependencies, and syntactic trees as powerful inductive biases to ground semantic discovery.\[5, 6, 7, 8, 9\]

Theoretical Foundations and the Formalization of Discovery

The conceptual lineage of Generalized Category Discovery is rooted in the progression from semi-supervised learning to Novel Category Discovery (NCD). While NCD assumes that a model is provided with a labeled base dataset and must cluster an unlabeled dataset consisting exclusively of novel categories, GCD represents a more pragmatic and difficult setting.\[1, 3, 4\] In GCD, the unlabeled set contains an unknown mixture of both seen and unseen classes, reflecting the "open-world" reality where new data streams often contain a combination of familiar and entirely new concepts.\[3, 4, 10\]

The mathematical formulation of this problem involves a labeled dataset DL​={(xi​,yi​)}i=1NL​​ with labels yi​∈CL​, and an unlabeled dataset DU​={xi​}i=NL​+1NL​+NU​​ where the latent labels yi​ belong to a broader set CL​∪CN​.\[2, 3\] The challenge is not only to cluster the CN​ samples but also to correctly assign the CL​ samples in the unlabeled set to their respective categories without the model being explicitly told which samples are novel and which are known.\[1, 3\] This creates two primary tensions: the model must avoid "class collision," where novel instances are forced into the boundaries of known categories, and "confirmation bias," where initial clustering errors are amplified through self-training.\[3, 11, 12\]

Feature

Closed-World

Open Set Recognition (OSR)

Novel Category Discovery (NCD)

Generalized Category Discovery (GCD)

**Known Class Access**

Full

Full

Labeled Base Data

Labeled Base Data

**Unlabeled Content**

Known only

Known + Unknown

Novel only

Known + Novel

**Goal**

Classification

Classify + Reject

Cluster New

Classify Seen + Cluster New

**Output Space**

Fixed

Fixed + "Unknown"

New Cluster IDs

Known IDs + New Cluster IDs

The transition toward GCD requires models to move beyond simple thresholding. While Open Set Recognition (OSR) focuses on rejecting outliers, GCD demands that those outliers be organized into meaningful, distinct categories.\[4, 10, 13, 14\] This is particularly relevant for software repositories, where "unknown" code might represent a new framework, a new language version, or a previously undocumented type of security vulnerability.\[7, 15, 16\]

Methodological Paradigms in Textual Category Discovery

Textual GCD leverages the rich semantic space of transformer-based language models but must adapt them for the discovery task. The prevailing architecture for this involves a two-stage approach: supervised pre-training on DL​ to learn categorical priors, followed by a semi-supervised discovery phase on DU​.\[1, 2, 3\]

Contrastive Learning and Representation Alignment

Contrastive learning serves as the engine for feature alignment in state-of-the-art GCD systems. By minimizing a contrastive loss, typically a variation of the InfoNCE objective, models pull together semantically similar pairs while pushing apart dissimilar ones.\[2, 11, 17\] In the absence of labels for the novel set, models generate "pseudo-positive" pairs through data augmentation or neighborhood retrieval.\[11, 17\]

Neighborhood Contrastive Learning (NCL) has become a standard, where the k-nearest neighbors of a sample in the feature space are treated as positives.\[11, 17\] However, this is prone to noise, especially in fine-grained text categories where different classes may share high lexical overlap.\[11\] To counter this, the STAR method introduces Comprehensive Semantic Similarities (CSS). Rather than binary positive/negative labels, STAR uses bidirectional Kullback-Leibler (KL) divergence in a logarithmic space to determine the relative semantic distance between all samples, allowing for a more fluid and accurate distribution of instances in the Euclidean embedding space.\[11, 17\] This prevents the "boundary overlap" that often occurs when known and novel classes are semantically close.\[2, 17\]

Prototypical Networks and Self-Training

Beyond instance-level contrast, GCD systems increasingly use prototypical representations. Prototypical networks maintain a "prototype" vector for each class, representing the cluster centroid in the embedding space.\[2, 3, 11\] In models like ProtoGCD, the model is equipped with a parametric prototypical classifier that handles both known and novel classes in a unified feature space.\[3\] This architectural choice is critical; earlier methods often used separate heads for known and novel classes, which led to a strong bias toward predicting known categories.\[3, 12\]

Self-training via self-distillation allows the model to learn from its own cluster assignments. A "teacher" network generates high-confidence pseudo-labels using a clustering algorithm like semi-supervised K-means++, and a "student" network is trained to predict these assignments.\[3, 11, 18\] To prevent the model from collapsing into a trivial solution where all samples are assigned to a single cluster, entropy regularization is applied to the output distribution, encouraging a balanced assignment across all possible discovered categories.\[3, 12, 19\]

L=Lsup​+Lunsup​+λH(P)

In the above equation, Lsup​ is the cross-entropy loss on labeled data, Lunsup​ is the consistency loss on unlabeled data, and H(P) is the entropy of the cluster assignments, scaled by a factor λ to ensure diversity in discovery.\[3, 12, 19\]

Encoding Predictable Structure: The Case of Software Repositories

Software resources represent a specialized category of text where the structure is not just a feature but a defining characteristic. A GitHub repository is a multi-modal artifact containing natural language (READMEs), structured source code, dependency specifications, and hierarchical organization.\[5, 6, 7, 8, 9, 20\] GCD in this domain can significantly outperform general-purpose NLP discovery by encoding these predictable structures as inductive biases.

Lexical and Syntactic Representation of Code

Code discovery begins at the snippet level, where models must understand both the "what" (semantics) and the "how" (syntax). Models like CodeBERT and UniXcoder treat code as a bimodal sequence of tokens and structure.\[5, 7, 15, 20\] UniXcoder, for instance, sequentializes the Abstract Syntax Tree (AST) using a one-to-one mapping function J to flatten the tree while retaining structural integrity.\[20\] Unlike simple pre-order traversal, this mapping uses unique suffixes to mark the entry and exit of child nodes, ensuring that the transformer can reconstruct the tree's nested relationships.\[20\]

Representation Layer

Data Source

Encoding Mechanism

Semantic Value

**Lexical**

Source Code Tokens

Subword Embedding (BPE)

Captures naming conventions and keywords

**Syntactic**

AST Nodes/Edges

Sequentialization / GNN

Captures logical structure and nesting

**Dependency**

PDG / CFG

Graph Neural Networks

Captures data and control flow

**Natural Language**

README / Comments

Transformer (BERT/RoBERTa)

Captures high-level intent and documentation

The importance of this structural encoding is demonstrated in vulnerability discovery. In smart contract analysis, CodeBERT-based embeddings have achieved up to 97% accuracy in identifying malicious patterns by analyzing the semantic and syntactic features of Solidity source code.\[15\] By mapping natural language descriptions and programming language structures into a common embedding space, models can discover new types of vulnerabilities that share similar logical flows with known ones.\[7, 15, 16\]

Graph Neural Networks for Structural Discovery

When the structure of a text resource is best represented as a graph—such as a Program Dependence Graph (PDG) or a Control Flow Graph (CFG)—Graph Neural Networks (GNNs) provide the most effective discovery mechanism.\[5, 6, 7\] GraphCode2Vec, for example, captures semantic program features through a synergistic combination of static program analysis and GNNs.\[6\] It utilizes the Jimple intermediate representation (IR) to simplify complex Java bytecode into a typed, three-address code that is easier for GNNs to process.\[6\]

A key innovation in this space is the AST-guided GNN, as seen in GNN-Coder.\[5\] This framework uses a frozen transformer to encode node content and a GNN to aggregate structural information across the tree.\[5\] It introduces ASTGPool, a topological pooling layer that assigns importance scores to nodes based on their degree of connectivity (child count), allowing the model to focus on the most "central" logical components of a code snippet.\[5\] This structural awareness allows GNN-based models to outperform syntax-only models like CodeBERT in tasks where the behavioral logic is more important than the specific tokens used.\[6, 7\]

Multi-Modal and Hierarchical Repository Analysis

Moving from individual files to the repository level, discovery becomes an exercise in understanding complex ecosystems. GitHub repositories possess a predictable hierarchy that can be leveraged to prune information and focus on core components.\[8, 9, 21\]

Hierarchical Code Trees and Dependency Mapping

Autonomous agents like RepoMaster demonstrate how to navigate these structures for discovery.\[8, 9\] Rather than ingesting every line of code—which would exceed the context limits of even modern LLMs—RepoMaster constructs a Hybrid Structural Repository Map.\[8, 9\] This map consists of three primary artifacts:

**Hierarchical Code Tree (HCT):** A nested package-module-class-function map that preserves the logical containment relationships of the project.\[8, 9\]
**Function Call Graph (FCG):** A graph where edges represent call relations between functions, allowing the model to track execution paths across different files.\[8, 9\]
**Module Dependency Graph (MDG):** A representation of import relationships that measures the coupling strength between different parts of the codebase.\[8, 9\]

By applying algorithms like personalized PageRank to the MDG, discovery systems can identify "central" modules that likely define the repository's primary category.\[9\] This is supplemented by module-level scoring that considers complexity, docstring richness, and Git commit history, providing a multi-faceted view of each component's relevance.\[9\]

The Semantic Weight of Directory Hierarchy

The physical layout of a repository serves as a powerful "directory-as-intent" inductive bias.\[21, 22\] In standard project layouts, the location of a file provides crucial context that a raw token-based model might miss.\[21, 22\] For instance, a file in `src/core/` is semantically distinct from one in `tests/` or `examples/`, even if they share similar code patterns.\[21\]

A standard TypeScript/Node.js project layout typically includes predictable entities:

`src/index.ts`: The primary entry point.
`services/` or `utils/`: Functional logic.
`package.json`: Metadata, dependencies, and environment configuration.\[22\]

GCD models that encode these paths can perform "progressive disclosure," where they first categorize the repository based on its high-level directory tree before drilling down into the most relevant modules for fine-grained discovery.\[9, 21\] This structured approach allows agents to build understanding layer by layer, maintaining a manageable "working memory" while exploring millions of potential pull requests and repositories.\[21, 23\]

Advanced Discovery with LLMs and Active Learning

The integration of Large Language Models (LLMs) into the GCD pipeline has addressed the "interpretability gap" in category discovery. While traditional clustering tells us _that_ a group exists, LLMs can tell us _what_ that group represents.\[19\]

The Loop Framework and Local Inconsistent Sampling

The Loop framework represents a state-of-the-art approach to active discovery using LLMs.\[19\] It addresses the lack of supervision for novel categories by identifying the most "informative" samples—those with neighborhood prediction inconsistency or high entropy in their cluster assignment.\[19\] These samples are then packaged into prompts and sent to an LLM, which uses its vast pre-trained knowledge to provide a semantic label or category name.\[19\]

This process is highly efficient; because LLMs are competent at comparing semantic similarities between sentences, they can provide feedback that helps the base model resolve "local inconsistencies" in its feature space.\[19\] This feedback loop reduces the need for human labeling while ensuring that discovered clusters correspond to real-world semantic concepts.\[19\]

Prompt Engineering for Structured Data

The effectiveness of LLMs in repository discovery depends heavily on prompt engineering that respects the data's structure.\[19, 24\] Context engineering for long-horizon tasks involves "compaction," where historical dialogue and Repositories’ architectural decisions are summarized to stay within token limits.\[21\] A structured context template might include:

**Role & Policy:** Setting the agent's behavior (e.g., "Analyze the following repository for functional novelty").\[21\]
**Evidence:** Providing retrieved directory structures, HCT segments, and MDG scores.\[21\]
**Task & State:** Defining the current stage of the discovery process.\[21\]

This approach allows agents like MMCTAgent to ingests large numbers of videos and image data, combined with textual metadata, to perform multi-modal reasoning across diverse collections.\[25\] In the software domain, this translates to an agent that can read a README, look at a dependency graph, and interpret a code snippet to determine if a repository represents a "novel deep learning framework variant".\[26, 27\]

Refined Discovery for Fine-Grained Categories

Fine-grained category discovery (FCDC) remains one of the most challenging frontiers in GCD, as the differences between categories can be extremely subtle.\[11, 24, 28\] In the context of code, this might mean distinguishing between two similar encryption libraries or two different versions of the same API.\[6, 28\]

Apt Attention and Spatial Prompting

AptGCD addresses this through "apt attention," mimicking the human brain's ability to refine local focus within a global context.\[28\] It introduces the Meta Visual Prompt (MVP), which delivers task-independent prompt initialization by adaptively self-learning unique inner-patch features.\[28\] In a textual or code-based context, this mirrors the process of identifying specific "trigger" tokens or syntactic patterns (the "local") while maintaining an understanding of the overall program logic (the "global").\[28, 29\]

By using a Prompt Transformer (PT), the model balances these local representations with global contextual guidance, preventing it from making skewed judgments based on a single variable name or comment.\[28\] Visualization of these features shows that AptGCD maintains stable feature capture for both known and novel classes, achieving a 9.2% improvement in "New" accuracy on fine-grained benchmarks.\[28\]

Expert Partitioning and Diversity

XCon (Expert-Contrastive Learning) offers another strategy for fine-grained discovery by partitioning the unlabeled dataset into sub-datasets using initial K-means clustering.\[30\] Contrastive learning is then performed independently on each sub-dataset.\[30\] This allows the model to "mine" the specific discriminative features that define a fine-grained category without those signals being drowned out by the noise of the entire dataset.\[30\]

Similarly, SEAL (Semantic-Aware Hierarchical Learning) leverages the inherent hierarchy of categories—where a "code repository" might belong to "web development," which then belongs to "React framework"—to guide discovery.\[31, 32\] By acknowledging that categories are not flat but structured, SEAL ensures that the model learns representations that respect the taxonomic relationships seen in the labeled data.\[31, 32\]

Evaluation Frameworks and Metric Integrity

The complexity of GCD requires specialized evaluation protocols that go beyond standard accuracy.\[13, 14, 18\] A model that correctly classifies known classes but fails to cluster novel ones is as ineffective as one that clusters novel ones but "forgets" the known categories.\[1, 3, 14\]

Harmonic Metrics and Error Estimation

The Harmonic Clustering Accuracy (HCA) has been proposed to provide a balanced view of performance.\[14, 18\] HCA calculates the harmonic mean between the classification accuracy on seen categories and the clustering accuracy on novel categories, ensuring that neither task is neglected.\[14, 18\]

Additionally, the estimation of the number of classes (k) in an unlabeled dataset is a critical hurdle. Traditional methods use a grid search which is computationally expensive. OpenGCD optimizes this protocol by using Brent’s algorithm, which can estimate the total class count up to 30.7 times faster than previous methods, typically converging within 12 epochs with an error rate as low as 4.5%.\[14, 18\]

Benchmark Dataset

Domain

Challenge

Key Metrics

**CIFAR-10/100**

Generic Image

Base Benchmarking

Accuracy, NMI, ARI

**CUB-200**

Fine-Grained

High Intra-class Similarity

HCA, ACC

**Herbarium19**

Fine-Grained

Long-tail Distribution

HCA, AUOSC

**SSB (Semantic Shift)**

Discovery

Degree of Class Overlap

Accuracy-New, Accuracy-All

**CSN (Code Search)**

Code/Software

Structural Complexity

MRR, MAM

For software repositories, MAM (Maximum Alignment Metric) is used to assess how well the code and text representations are separated in the embedding space, which is directly linked to the model's ability to retrieve and discover matching code snippets.\[5\]

Addressing Open Space Risk

One of the significant threats in GCD is "open space risk"—the risk that a model will assign a novel sample to a known class boundary with high confidence.\[14, 33\] To mitigate this, Adaptive Negative Samples (ANS) can be used to generate synthetic "unknown" samples during training.\[33\] These synthetic samples provide the model with a "rejection" target, helping it learn a more robust decision boundary that reserves space for novel categories discovered in the future.\[10, 13, 33\]

Practical Implementation and System Architecture

The transition of GCD from academic theory to industry application, particularly in large-scale systems like Amazon or GitHub, involves significant engineering considerations regarding environment, data management, and training stability.\[12, 14, 31\]

Software and Hardware Environments

Modern GCD frameworks are typically developed using PyTorch or PaddlePaddle.\[28\] High-performance discovery requires environments with significant GPU resources, such as those supporting CUDA 11.7 or later.\[28\] The implementation of frameworks like AptGCD involves centralized configuration management (via `config.py`) to handle dataset paths, log directories, and pre-trained weights from backbones like DINO or DINOv2.\[28, 31, 32\]

The training process for structured software resources often utilizes specialized tools:

**Soot:** Used for static program analysis and IR generation.\[6\]
**Jimple:** A simplified three-address code representation.\[6\]
**Docker:** Used to set up isolated, reproducible environments for executing and verifying discovered code behaviors.\[23\]

Training Stability and Confirmation Bias

A major technical challenge in GCD is maintaining training stability during the self-training phase. If the initial clustering is noisy, the model will reinforce its own errors—a phenomenon known as confirmation bias.\[3, 11, 34\] To suppress this, models like Deep Aligned Clustering (DAC) and DAPL utilize filtering mechanisms to remove inconsistent or low-confidence pseudo-labels during the clustering process.\[3, 11\]

Regularization also plays a vital role. Simple "light-touch" compression or entropy maximization across the batch can prevent the model from plateauing or converging on trivial solutions.\[3, 12, 21\] In software datasets, this is often coupled with "exemplar selection," where the Dissimilarity-based Sparse Subset Selection (DS3) algorithm is used to pick the most informative and diverse samples from known classes to maintain the model's categorical memory.\[14, 18\]

Future Horizons: CCD, FCD, and Beyond

As the field of category discovery matures, researchers are pushing beyond the "one-shot" discovery setting toward more dynamic and distributed environments.\[1, 4\]

Continual Category Discovery (CCD)

Continual Category Discovery addresses the reality that discovery is an ongoing process. A learning agent in a real-world software repository will be exposed to a continuous sequence of tasks and tasks, each potentially containing new frameworks or code patterns.\[1, 4, 24\] C-GCD systems must be able to identify novel classes from unlabeled data while retaining knowledge of known classes over time, without the luxury of retraining on the entire historical dataset.\[1, 24\] This requires the dynamic updating of classifier weights and prototypes while maintaining consistent feature alignment to prevent "representation drift".\[3, 24\]

Federated and Decentralized Discovery

In privacy-sensitive domains—such as discovering security vulnerabilities across private corporate repositories—Federated Category Discovery (FCD) is essential.\[4, 25\] FCD allows multiple clients to collaboratively discover new categories without sharing their raw data.\[4\] This decentralized approach focuses on identifying "global" novel categories that appear across multiple sites, providing a broader view of emerging trends while respecting data regulatory practices.\[1, 4\]

Autonomous Engineering Agents

The ultimate application of GCD for structured software resources is the development of autonomous engineering agents like RepoMaster and MMCTAgent.\[8, 9, 25\] These agents do not just classify; they explore. By constructing hierarchical maps, analyzing function calls, and using LLMs to name and understand discovered clusters, these agents can autonomously "learn" the structure and purpose of an unfamiliar codebase.\[8, 9, 26\]

This capability is foundational for the "Immersion in the GitHub Universe," where agents process millions of pull requests to build verified software engineering datasets at an unprecedented scale.\[23\] As these systems become more adept at identifying and re-using modular components from the vast collection of open-source repositories, the distinction between "human" and "machine" software engineering will continue to blur, driven by the structural intelligence of generalized category discovery.\[8, 23\]

Synthesis of Discovery Strategies for Structured Text

The effective discovery of categories in text resources with predictable structures relies on a multi-layered strategy that integrates lexical, syntactic, and hierarchical information. By encoding these structures as inductive biases, models can overcome the ambiguity inherent in raw text.

**Structural Anchoring:** Utilizing ASTs and PDGs to anchor semantic discovery in the logical logic of the code rather than just token frequency.\[5, 6, 20\]
**Hierarchical Pruning:** Using directory structures and dependency graphs to map large repositories and identify core components for analysis.\[8, 9, 21\]
**Cross-Modal Alignment:** Mapping natural language intent (READMEs) and structural implementation (Code) into a shared space for more robust discovery.\[5, 15, 20\]
**Active Refinement:** Leveraging LLMs to bridge the interpretability gap and provide semantic labels for discovered clusters.\[19\]
**Robust Evaluation:** Using harmonic metrics and open-space risk mitigation to ensure that discovery does not compromise the recognition of known categories.\[14, 18, 33\]

As software repositories continue to evolve as the primary repository of human technical knowledge, the development of sophisticated GCD frameworks will be the key to unlocking the full potential of this data, enabling systems that can truly navigate and master the open world.

\-\-\------------------------------------------------------------------------------

arXiv:2303.15975v1 \[cs.CV\] 28 Mar 2023, [https://arxiv.org/pdf/2303.15975](https://www.google.com/url?sa=E&q=https%3A%2F%2Farxiv.org%2Fpdf%2F2303.15975)
Transfer and Alignment Network for Generalized Category Discovery - arXiv, [https://arxiv.org/html/2312.16467v1](https://www.google.com/url?sa=E&q=https%3A%2F%2Farxiv.org%2Fhtml%2F2312.16467v1)
ProtoGCD: Unified and Unbiased Prototype Learning for Generalized Category Discovery - IEEE Computer Society, [https://www.computer.org/csdl/journal/tp/2025/07/10948388/25BYRtz1Evm](https://www.google.com/url?sa=E&q=https%3A%2F%2Fwww.computer.org%2Fcsdl%2Fjournal%2Ftp%2F2025%2F07%2F10948388%2F25BYRtz1Evm)
Category Discovery: An Open-World Perspective - arXiv, [https://arxiv.org/html/2509.22542v1](https://www.google.com/url?sa=E&q=https%3A%2F%2Farxiv.org%2Fhtml%2F2509.22542v1)
GNN-Coder: Boosting Semantic Code Retrieval with Combined GNN and Transformer - arXiv, [https://arxiv.org/html/2502.15202v1](https://www.google.com/url?sa=E&q=https%3A%2F%2Farxiv.org%2Fhtml%2F2502.15202v1)
GraphCode2Vec: Generic Code Embedding via Lexical ... - ORBilu, [https://orbilu.uni.lu/bitstream/10993/53862/1/MSR22.pdf](https://www.google.com/url?sa=E&q=https%3A%2F%2Forbilu.uni.lu%2Fbitstream%2F10993%2F53862%2F1%2FMSR22.pdf)
Source Code Vulnerability Detection: Combining Code Language Models and Code Property Graphs - arXiv, [https://arxiv.org/html/2404.14719v1](https://www.google.com/url?sa=E&q=https%3A%2F%2Farxiv.org%2Fhtml%2F2404.14719v1)
RepoMaster: Autonomous Exploration and Understanding of GitHub Repositories for Complex Task Solving - arXiv, [https://arxiv.org/html/2505.21577v2](https://www.google.com/url?sa=E&q=https%3A%2F%2Farxiv.org%2Fhtml%2F2505.21577v2)
NeurIPS Poster RepoMaster: Autonomous Exploration and Understanding of GitHub Repositories for Complex Task Solving, [https://neurips.cc/virtual/2025/poster/117270](https://www.google.com/url?sa=E&q=https%3A%2F%2Fneurips.cc%2Fvirtual%2F2025%2Fposter%2F117270)
Are open set classification methods effective on large-scale datasets? - PMC, [https://pmc.ncbi.nlm.nih.gov/articles/PMC7473573/](https://www.google.com/url?sa=E&q=https%3A%2F%2Fpmc.ncbi.nlm.nih.gov%2Farticles%2FPMC7473573%2F)
A Generic Method for Fine-grained Category ... - ACL Anthology, [https://aclanthology.org/2024.emnlp-main.208.pdf](https://www.google.com/url?sa=E&q=https%3A%2F%2Faclanthology.org%2F2024.emnlp-main.208.pdf)
CVMI-Lab/SimGCD: (ICCV 2023) Parametric Classification for Generalized Category Discovery: A Baseline Study - GitHub, [https://github.com/CVMI-Lab/SimGCD](https://www.google.com/url?sa=E&q=https%3A%2F%2Fgithub.com%2FCVMI-Lab%2FSimGCD)
Are open set classification methods effective on large-scale datasets? \| PLOS One, [https://journals.plos.org/plosone/article?id=10.1371/journal.pone.0238302](https://www.google.com/url?sa=E&q=https%3A%2F%2Fjournals.plos.org%2Fplosone%2Farticle%3Fid%3D10.1371%2Fjournal.pone.0238302)
Fulin-Gao/OpenGCD - GitHub, [https://github.com/Fulin-Gao/OpenGCD](https://www.google.com/url?sa=E&q=https%3A%2F%2Fgithub.com%2FFulin-Gao%2FOpenGCD)
(PDF) CodeBERT-Based Embeddings for Detecting Vulnerable Smart Contracts, [https://www.researchgate.net/publication/396452173\_CodeBERT-Based\_Embeddings\_for\_Detecting\_Vulnerable\_Smart\_Contracts](https://www.google.com/url?sa=E&q=https%3A%2F%2Fwww.researchgate.net%2Fpublication%2F396452173_CodeBERT-Based_Embeddings_for_Detecting_Vulnerable_Smart_Contracts)
Facing Unknown: Open-World Encrypted Traffic Classification Based on Contrastive Pre-Training - arXiv, [https://arxiv.org/pdf/2308.16861](https://www.google.com/url?sa=E&q=https%3A%2F%2Farxiv.org%2Fpdf%2F2308.16861)
A Generic Method for Fine-grained Category Discovery in Natural Language Texts - arXiv, [https://arxiv.org/html/2406.13103v1](https://www.google.com/url?sa=E&q=https%3A%2F%2Farxiv.org%2Fhtml%2F2406.13103v1)
OpenGCD: Assisting Open World Recognition with Generalized ..., [https://arxiv.org/abs/2308.06926](https://www.google.com/url?sa=E&q=https%3A%2F%2Farxiv.org%2Fabs%2F2308.06926)
Generalized Category Discovery with Large Language Models in the Loop - arXiv, [https://arxiv.org/html/2312.10897v1](https://www.google.com/url?sa=E&q=https%3A%2F%2Farxiv.org%2Fhtml%2F2312.10897v1)
jiangyanjie/Deep-Learning-Based-Software-Engineering ... - GitHub, [https://github.com/jiangyanjie/Deep-Learning-Based-Software-Engineering](https://www.google.com/url?sa=E&q=https%3A%2F%2Fgithub.com%2Fjiangyanjie%2FDeep-Learning-Based-Software-Engineering)
hello-agents/docs/chapter9/Chapter9-Context-Engineering.md at main - GitHub, [https://github.com/datawhalechina/hello-agents/blob/main/docs/chapter9/Chapter9-Context-Engineering.md](https://www.google.com/url?sa=E&q=https%3A%2F%2Fgithub.com%2Fdatawhalechina%2Fhello-agents%2Fblob%2Fmain%2Fdocs%2Fchapter9%2FChapter9-Context-Engineering.md)
How to Perform OCR with Multi Modal LLMs - DEV Community, [https://dev.to/stephenc222/how-to-perform-ocr-with-multi-modal-llms-2m6l](https://www.google.com/url?sa=E&q=https%3A%2F%2Fdev.to%2Fstephenc222%2Fhow-to-perform-ocr-with-multi-modal-llms-2m6l)
Immersion in the GitHub Universe: Scaling Coding Agents to Mastery - ResearchGate, [https://www.researchgate.net/publication/400661900\_Immersion\_in\_the\_GitHub\_Universe\_Scaling\_Coding\_Agents\_to\_Mastery](https://www.google.com/url?sa=E&q=https%3A%2F%2Fwww.researchgate.net%2Fpublication%2F400661900_Immersion_in_the_GitHub_Universe_Scaling_Coding_Agents_to_Mastery)
Learning Like Humans: Analogical Concept Learning for Generalized Category Discovery - ResearchGate, [https://www.researchgate.net/publication/403032068\_Learning\_Like\_Humans\_Analogical\_Concept\_Learning\_for\_Generalized\_Category\_Discovery](https://www.google.com/url?sa=E&q=https%3A%2F%2Fwww.researchgate.net%2Fpublication%2F403032068_Learning_Like_Humans_Analogical_Concept_Learning_for_Generalized_Category_Discovery)
microsoft/MMCTAgent: Multi-modal Critical Thinking Agent Framework for Complex Visual Reasoning - GitHub, [https://github.com/microsoft/MMCTAgent](https://www.google.com/url?sa=E&q=https%3A%2F%2Fgithub.com%2Fmicrosoft%2FMMCTAgent)
AutoSOTA: An End-to-End Automated Research System for State-of-the-Art AI Model Discovery - arXiv, [https://arxiv.org/html/2604.05550v1](https://www.google.com/url?sa=E&q=https%3A%2F%2Farxiv.org%2Fhtml%2F2604.05550v1)
GitHub - HKUDS/RAG-Anything: "RAG-Anything: All-in-One RAG Framework", [https://github.com/HKUDS/RAG-Anything](https://www.google.com/url?sa=E&q=https%3A%2F%2Fgithub.com%2FHKUDS%2FRAG-Anything)
Less Attention is More: Prompt Transformer for ... - CVF Open Access, [http://openaccess.thecvf.com/content/CVPR2025/papers/Zhang\_Less\_Attention\_is\_More\_Prompt\_Transformer\_for\_Generalized\_Category\_Discovery\_CVPR\_2025\_paper.pdf](https://www.google.com/url?sa=E&q=http%3A%2F%2Fopenaccess.thecvf.com%2Fcontent%2FCVPR2025%2Fpapers%2FZhang_Less_Attention_is_More_Prompt_Transformer_for_Generalized_Category_Discovery_CVPR_2025_paper.pdf)
Neural Exec: Learning (and Learning from) Execution Triggers for Prompt Injection Attacks, [https://www.cydcampus.admin.ch/dam/fr/sd-web/xODSpTZOZ4Ji/Neural%20Exec%3B%20Learning%20(and%20Learning%20from)%20Execution%20Triggers%20for%20Prompt%20Injection%20Attacks.pdf](https://www.google.com/url?sa=E&q=https%3A%2F%2Fwww.cydcampus.admin.ch%2Fdam%2Ffr%2Fsd-web%2FxODSpTZOZ4Ji%2FNeural%2520Exec%253B%2520Learning%2520(and%2520Learning%2520from)%2520Execution%2520Triggers%2520for%2520Prompt%2520Injection%2520Attacks.pdf)
YiXXin/XCon: XCon: Learning with Experts for Fine-grained Category Discovery - GitHub, [https://github.com/YiXXin/XCon](https://www.google.com/url?sa=E&q=https%3A%2F%2Fgithub.com%2FYiXXin%2FXCon)
Visual-AI/SEAL: \[NeurIPS 2025\] SEAL: Semantic-Aware Hierarchical Learning for Generalized Category Discovery - GitHub, [https://github.com/Visual-AI/SEAL](https://www.google.com/url?sa=E&q=https%3A%2F%2Fgithub.com%2FVisual-AI%2FSEAL)
\[ICLR2024\] SPTNet: An Efficient Alternative Framework for Generalized Category Discovery with Spatial Prompt Tuning - GitHub, [https://github.com/Visual-AI/SPTNet](https://www.google.com/url?sa=E&q=https%3A%2F%2Fgithub.com%2FVisual-AI%2FSPTNet)
Open world classification with adaptive negative samples - Amazon ..., [https://www.amazon.science/publications/open-world-classification-with-adaptive-negative-samples](https://www.google.com/url?sa=E&q=https%3A%2F%2Fwww.amazon.science%2Fpublications%2Fopen-world-classification-with-adaptive-negative-samples)
Neighborhood-Regularized Self-Training for Learning with Few Labels - PMC, [https://pmc.ncbi.nlm.nih.gov/articles/PMC10851329/](https://www.google.com/url?sa=E&q=https%3A%2F%2Fpmc.ncbi.nlm.nih.gov%2Farticles%2FPMC10851329%2F)

