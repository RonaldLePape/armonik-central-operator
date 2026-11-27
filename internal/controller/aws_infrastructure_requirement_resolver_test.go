package controller

import (
	"context"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/eks"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/aws/aws-sdk-go-v2/service/elasticloadbalancing"
	elbtypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancing/types"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

type fakeEKSClient struct {
	output      *eks.DescribeClusterOutput
	err         error
	clusterName string
	calls       int
}

func (c *fakeEKSClient) DescribeCluster(
	_ context.Context,
	input *eks.DescribeClusterInput,
	_ ...func(*eks.Options),
) (*eks.DescribeClusterOutput, error) {
	c.calls++
	c.clusterName = aws.ToString(input.Name)
	return c.output, c.err
}

type fakeEC2Client struct {
	output *ec2.DescribeNetworkInterfacesOutput
	err    error
	input  *ec2.DescribeNetworkInterfacesInput
	calls  int

	securityGroupsOutput *ec2.DescribeSecurityGroupsOutput
	securityGroupsErr    error
	securityGroupsInput  *ec2.DescribeSecurityGroupsInput
	securityGroupsCalls  int
}

func (c *fakeEC2Client) DescribeNetworkInterfaces(
	_ context.Context,
	input *ec2.DescribeNetworkInterfacesInput,
	_ ...func(*ec2.Options),
) (*ec2.DescribeNetworkInterfacesOutput, error) {
	c.calls++
	c.input = input
	return c.output, c.err
}

func (c *fakeEC2Client) DescribeSecurityGroups(
	_ context.Context,
	input *ec2.DescribeSecurityGroupsInput,
	_ ...func(*ec2.Options),
) (*ec2.DescribeSecurityGroupsOutput, error) {
	c.securityGroupsCalls++
	c.securityGroupsInput = input
	return c.securityGroupsOutput, c.securityGroupsErr
}

type fakeELBClient struct {
	loadBalancersOutput *elasticloadbalancing.DescribeLoadBalancersOutput
	tagsOutput          *elasticloadbalancing.DescribeTagsOutput
	err                 error
	describeCalls       int
	tagCalls            int
}

func (c *fakeELBClient) DescribeLoadBalancers(
	_ context.Context,
	_ *elasticloadbalancing.DescribeLoadBalancersInput,
	_ ...func(*elasticloadbalancing.Options),
) (*elasticloadbalancing.DescribeLoadBalancersOutput, error) {
	c.describeCalls++
	return c.loadBalancersOutput, c.err
}

func (c *fakeELBClient) DescribeTags(
	_ context.Context,
	_ *elasticloadbalancing.DescribeTagsInput,
	_ ...func(*elasticloadbalancing.Options),
) (*elasticloadbalancing.DescribeTagsOutput, error) {
	c.tagCalls++
	return c.tagsOutput, c.err
}

func newAWSInfrastructureTestEnvironment(
	name string,
	clusterName string,
) *unstructured.Unstructured {
	environment := newTestArmoniKEnvironment()
	environment.SetName(name)

	Expect(unstructured.SetNestedField(
		environment.Object,
		"aws",
		"spec",
		"provider",
	)).To(Succeed())

	Expect(unstructured.SetNestedField(
		environment.Object,
		"eu-west-3",
		"spec",
		"target",
		"region",
	)).To(Succeed())

	Expect(unstructured.SetNestedField(
		environment.Object,
		clusterName,
		"status",
		"platform",
		"kubernetes",
		"clusterName",
	)).To(Succeed())

	return environment
}

func createAWSInfrastructureTestManagementPlane(
	ctx context.Context,
	roleARN string,
) *platformv1alpha1.ManagementPlane {
	managementPlane := &platformv1alpha1.ManagementPlane{
		ObjectMeta: metav1.ObjectMeta{
			Name: defaultManagementPlaneName,
		},
		Spec: platformv1alpha1.ManagementPlaneSpec{
			AWS: &platformv1alpha1.ManagementPlaneAWSSpec{
				RoleARN: roleARN,
			},
		},
	}

	Expect(k8sClient.Create(ctx, managementPlane)).To(Succeed())

	DeferCleanup(func() {
		_ = k8sClient.Delete(ctx, managementPlane)
	})

	return managementPlane
}

var _ = Describe("AWS infrastructure requirement resolver", func() {
	It("resolves the EKS cluster security group", func() {
		ctx := context.Background()

		const (
			environmentName = "aws-infrastructure-test"
			clusterName     = "aws-infrastructure-test-0123456789ab"
			vpcID           = "vpc-0123456789abcdef0"
			securityGroupID = "sg-0123456789abcdef0"
			roleARN         = "arn:aws:iam::123456789012:role/IDP-ManagementPlane"
		)

		createAWSInfrastructureTestManagementPlane(ctx, roleARN)
		environment := newAWSInfrastructureTestEnvironment(environmentName, clusterName)

		identityProvider := &fakeAWSIdentityProvider{
			cfg: aws.Config{Region: "eu-west-3"},
		}

		eksClient := &fakeEKSClient{
			output: &eks.DescribeClusterOutput{
				Cluster: &ekstypes.Cluster{
					Name: aws.String(clusterName),
					ResourcesVpcConfig: &ekstypes.VpcConfigResponse{
						VpcId:                  aws.String(vpcID),
						ClusterSecurityGroupId: aws.String(securityGroupID),
					},
				},
			},
		}

		resolver := &AWSInfrastructureRequirementResolver{
			Client:              k8sClient,
			AWSIdentityProvider: identityProvider,
			EKSClientFactory: func(_ aws.Config) EKSClient {
				return eksClient
			},
		}

		resources, err := resolver.Resolve(
			ctx,
			environment,
			[]platformv1alpha1.InfrastructureRequirement{
				{
					RequirementName: "clusterSecurityGroup",
					ResourceType:    "SecurityGroup",
					Role:            "ClusterSecurityGroup",
				},
			},
			nil,
		)

		Expect(err).NotTo(HaveOccurred())
		Expect(identityProvider.calls).To(Equal(1))
		Expect(identityProvider.roleARN).To(Equal(roleARN))
		Expect(identityProvider.region).To(Equal("eu-west-3"))
		Expect(eksClient.calls).To(Equal(1))
		Expect(eksClient.clusterName).To(Equal(clusterName))

		resourceList, found := resources["clusterSecurityGroup"]
		Expect(found).To(BeTrue())
		Expect(resourceList.Items).To(HaveLen(1))

		resource := resourceList.Items[0]
		Expect(resource.Provider).To(Equal("aws"))
		Expect(resource.ResourceType).To(Equal("SecurityGroup"))
		Expect(resource.Role).To(Equal("ClusterSecurityGroup"))
		Expect(resource.ID).To(Equal(securityGroupID))
		Expect(resource.Ownership).To(Equal("Confirmed"))
		Expect(resource.Attributes).To(Equal(map[string]string{
			"clusterName": clusterName,
			"vpcId":       vpcID,
		}))
	})

	It("resolves EKS workload network interfaces", func() {
		ctx := context.Background()

		const (
			environmentName = "aws-network-interface-test"
			clusterName     = "aws-network-interface-test-0123456789ab"
			roleARN         = "arn:aws:iam::123456789012:role/IDP-ManagementPlane"
		)

		createAWSInfrastructureTestManagementPlane(ctx, roleARN)
		environment := newAWSInfrastructureTestEnvironment(environmentName, clusterName)

		identityProvider := &fakeAWSIdentityProvider{
			cfg: aws.Config{Region: "eu-west-3"},
		}

		ec2Client := &fakeEC2Client{
			output: &ec2.DescribeNetworkInterfacesOutput{
				NetworkInterfaces: []ec2types.NetworkInterface{
					{
						NetworkInterfaceId: aws.String("eni-11111111111111111"),
						VpcId:              aws.String("vpc-11111111111111111"),
						SubnetId:           aws.String("subnet-11111111111111111"),
						PrivateIpAddress:   aws.String("10.0.1.10"),
						Description:        aws.String("aws-K8S-i-0123456789"),
						Status:             ec2types.NetworkInterfaceStatus("in-use"),
						Attachment: &ec2types.NetworkInterfaceAttachment{
							InstanceId: aws.String("i-0123456789abcdef0"),
						},
					},
					{
						NetworkInterfaceId: aws.String("eni-22222222222222222"),
						VpcId:              aws.String("vpc-11111111111111111"),
						SubnetId:           aws.String("subnet-22222222222222222"),
						Status:             ec2types.NetworkInterfaceStatus("available"),
					},
				},
			},
		}

		resolver := &AWSInfrastructureRequirementResolver{
			Client:              k8sClient,
			AWSIdentityProvider: identityProvider,
			EC2ClientFactory: func(_ aws.Config) EC2Client {
				return ec2Client
			},
		}

		resources, err := resolver.Resolve(
			ctx,
			environment,
			[]platformv1alpha1.InfrastructureRequirement{
				{
					RequirementName: "clusterWorkloadNetworkInterfaces",
					ResourceType:    "NetworkInterface",
					Role:            "ClusterWorkloadNetwork",
				},
			},
			nil,
		)

		Expect(err).NotTo(HaveOccurred())
		Expect(ec2Client.calls).To(Equal(1))
		Expect(ec2Client.input.Filters).To(ConsistOf(
			ec2types.Filter{
				Name:   aws.String("tag:eks:eni:owner"),
				Values: []string{"amazon-vpc-cni"},
			},
			ec2types.Filter{
				Name:   aws.String("tag:cluster.k8s.amazonaws.com/name"),
				Values: []string{clusterName},
			},
		))

		resourceList := resources["clusterWorkloadNetworkInterfaces"]
		Expect(resourceList.Items).To(HaveLen(2))

		Expect(resourceList.Items[0].ID).To(Equal("eni-11111111111111111"))
		Expect(resourceList.Items[0].Provider).To(Equal("aws"))
		Expect(resourceList.Items[0].ResourceType).To(Equal("NetworkInterface"))
		Expect(resourceList.Items[0].Role).To(Equal("ClusterWorkloadNetwork"))
		Expect(resourceList.Items[0].Ownership).To(Equal("Confirmed"))
		Expect(resourceList.Items[0].Attributes).To(Equal(map[string]string{
			"clusterName":      clusterName,
			"vpcId":            "vpc-11111111111111111",
			"subnetId":         "subnet-11111111111111111",
			"status":           "in-use",
			"privateIpAddress": "10.0.1.10",
			"description":      "aws-K8S-i-0123456789",
			"instanceId":       "i-0123456789abcdef0",
		}))
		Expect(resourceList.Items[1].ID).To(Equal("eni-22222222222222222"))
		Expect(resourceList.Items[1].Attributes["status"]).To(Equal("available"))
	})

	It("resolves Classic ELBs owned by the EKS cluster", func() {
		ctx := context.Background()

		const (
			environmentName = "aws-load-balancer-test"
			clusterName     = "aws-load-balancer-test-0123456789ab"
			roleARN         = "arn:aws:iam::123456789012:role/IDP-ManagementPlane"
		)

		createAWSInfrastructureTestManagementPlane(ctx, roleARN)
		environment := newAWSInfrastructureTestEnvironment(environmentName, clusterName)

		identityProvider := &fakeAWSIdentityProvider{
			cfg: aws.Config{Region: "eu-west-3"},
		}

		elbClient := &fakeELBClient{
			loadBalancersOutput: &elasticloadbalancing.DescribeLoadBalancersOutput{
				LoadBalancerDescriptions: []elbtypes.LoadBalancerDescription{
					{
						LoadBalancerName: aws.String("abc123"),
						DNSName:          aws.String("abc123.eu-west-3.elb.amazonaws.com"),
						VPCId:            aws.String("vpc-11111111111111111"),
						Subnets: []string{
							"subnet-11111111111111111",
							"subnet-22222222222222222",
						},
						SecurityGroups: []string{
							"sg-11111111111111111",
						},
					},
				},
			},
			tagsOutput: &elasticloadbalancing.DescribeTagsOutput{
				TagDescriptions: []elbtypes.TagDescription{
					{
						LoadBalancerName: aws.String("abc123"),
						Tags: []elbtypes.Tag{
							{
								Key:   aws.String("kubernetes.io/cluster/" + clusterName),
								Value: aws.String("owned"),
							},
							{
								Key:   aws.String("kubernetes.io/service-name"),
								Value: aws.String("armonik/armonik-ingress"),
							},
						},
					},
				},
			},
		}

		resolver := &AWSInfrastructureRequirementResolver{
			Client:              k8sClient,
			AWSIdentityProvider: identityProvider,
			ELBClientFactory: func(_ aws.Config) ELBClient {
				return elbClient
			},
		}

		resources, err := resolver.Resolve(
			ctx,
			environment,
			[]platformv1alpha1.InfrastructureRequirement{
				{
					RequirementName: "clusterIngressLoadBalancers",
					ResourceType:    "LoadBalancer",
					Role:            "ClusterIngress",
				},
			},
			nil,
		)

		Expect(err).NotTo(HaveOccurred())
		Expect(elbClient.describeCalls).To(Equal(1))
		Expect(elbClient.tagCalls).To(Equal(1))

		resourceList := resources["clusterIngressLoadBalancers"]
		Expect(resourceList.Items).To(HaveLen(1))

		resource := resourceList.Items[0]
		Expect(resource.ID).To(Equal("abc123"))
		Expect(resource.Provider).To(Equal("aws"))
		Expect(resource.ResourceType).To(Equal("LoadBalancer"))
		Expect(resource.Role).To(Equal("ClusterIngress"))
		Expect(resource.Ownership).To(Equal("Confirmed"))
		Expect(resource.Attributes).To(Equal(map[string]string{
			"clusterName":    clusterName,
			"dnsName":        "abc123.eu-west-3.elb.amazonaws.com",
			"vpcId":          "vpc-11111111111111111",
			"subnets":        "subnet-11111111111111111,subnet-22222222222222222",
			"securityGroups": "sg-11111111111111111",
			"serviceName":    "armonik/armonik-ingress",
		}))
	})

	It("resolves security groups owned by cluster ingress load balancers", func() {
		ctx := context.Background()

		const (
			environmentName = "aws-ingress-security-group-test"
			clusterName     = "aws-ingress-security-group-test-0123456789ab"
			roleARN         = "arn:aws:iam::123456789012:role/IDP-ManagementPlane"
			securityGroupID = "sg-0123456789abcdef0"
		)

		createAWSInfrastructureTestManagementPlane(ctx, roleARN)
		environment := newAWSInfrastructureTestEnvironment(environmentName, clusterName)

		identityProvider := &fakeAWSIdentityProvider{
			cfg: aws.Config{Region: "eu-west-3"},
		}

		elbClient := &fakeELBClient{
			loadBalancersOutput: &elasticloadbalancing.DescribeLoadBalancersOutput{
				LoadBalancerDescriptions: []elbtypes.LoadBalancerDescription{
					{
						LoadBalancerName: aws.String("abc123"),
						SecurityGroups:   []string{securityGroupID},
					},
				},
			},
			tagsOutput: &elasticloadbalancing.DescribeTagsOutput{
				TagDescriptions: []elbtypes.TagDescription{
					{
						LoadBalancerName: aws.String("abc123"),
						Tags: []elbtypes.Tag{
							{
								Key:   aws.String("kubernetes.io/cluster/" + clusterName),
								Value: aws.String("owned"),
							},
						},
					},
				},
			},
		}

		ec2Client := &fakeEC2Client{
			securityGroupsOutput: &ec2.DescribeSecurityGroupsOutput{
				SecurityGroups: []ec2types.SecurityGroup{
					{
						GroupId:     aws.String(securityGroupID),
						GroupName:   aws.String("k8s-elb-abc123"),
						Description: aws.String("Security group for Kubernetes ELB abc123"),
						VpcId:       aws.String("vpc-11111111111111111"),
						Tags: []ec2types.Tag{
							{
								Key:   aws.String("kubernetes.io/cluster/" + clusterName),
								Value: aws.String("owned"),
							},
						},
					},
				},
			},
		}

		resolver := &AWSInfrastructureRequirementResolver{
			Client:              k8sClient,
			AWSIdentityProvider: identityProvider,
			ELBClientFactory: func(_ aws.Config) ELBClient {
				return elbClient
			},
			EC2ClientFactory: func(_ aws.Config) EC2Client {
				return ec2Client
			},
		}

		resources, err := resolver.Resolve(
			ctx,
			environment,
			[]platformv1alpha1.InfrastructureRequirement{
				{
					RequirementName: "clusterIngressSecurityGroups",
					ResourceType:    "SecurityGroup",
					Role:            "ClusterIngress",
				},
			},
			nil,
		)

		Expect(err).NotTo(HaveOccurred())
		Expect(elbClient.describeCalls).To(Equal(1))
		Expect(elbClient.tagCalls).To(Equal(1))
		Expect(ec2Client.securityGroupsCalls).To(Equal(1))
		Expect(ec2Client.securityGroupsInput.GroupIds).To(ConsistOf(securityGroupID))

		resourceList := resources["clusterIngressSecurityGroups"]
		Expect(resourceList.Items).To(HaveLen(1))

		resource := resourceList.Items[0]
		Expect(resource.ID).To(Equal(securityGroupID))
		Expect(resource.Provider).To(Equal("aws"))
		Expect(resource.ResourceType).To(Equal("SecurityGroup"))
		Expect(resource.Role).To(Equal("ClusterIngress"))
		Expect(resource.Ownership).To(Equal("Confirmed"))
		Expect(resource.Attributes).To(Equal(map[string]string{
			"clusterName": clusterName,
			"vpcId":       "vpc-11111111111111111",
			"groupName":   "k8s-elb-abc123",
			"description": "Security group for Kubernetes ELB abc123",
		}))
	})
})
